package cli

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const (
	panelLatestReleaseURL = "https://api.github.com/repos/stbmrg/noctra-ui/releases/latest"
	panelBetaReleaseURL   = "https://api.github.com/repos/stbmrg/noctra-ui-dev/releases/tags/beta"
	panelUpdateAssetLimit = 64 << 20
	panelUpdateBinLimit   = 96 << 20
)

type cliPanelAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type cliPanelRelease struct {
	TagName string          `json:"tag_name"`
	Body    string          `json:"body"`
	Assets  []cliPanelAsset `json:"assets"`
}

func cliPanelAssetName() (string, error) {
	switch runtime.GOARCH {
	case "amd64", "arm64":
		return "noctra-ui-linux-" + runtime.GOARCH + ".tar.gz", nil
	default:
		return "", fmt.Errorf("unsupported architecture %s", runtime.GOARCH)
	}
}

func cliFetchPanelRelease(ctx context.Context, channel string) (*cliPanelRelease, error) {
	url := panelLatestReleaseURL
	if channel == "beta" {
		url = panelBetaReleaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "noctra-ui-cli")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	var release cliPanelRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return nil, err
	}
	release.TagName = strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	if release.TagName == "" || strings.ContainsAny(release.TagName, " /\\") {
		return nil, fmt.Errorf("unexpected release tag %q", release.TagName)
	}
	return &release, nil
}

func cliFetchBytes(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("invalid download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "noctra-ui-cli")
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned %s", resp.Status)
	}
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("download is too large")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download is too large")
	}
	return data, nil
}

func cliVerifySHA(data, checksum []byte) error {
	fields := strings.Fields(string(checksum))
	if len(fields) == 0 {
		return fmt.Errorf("empty SHA256 file")
	}
	expected, err := hex.DecodeString(fields[0])
	if err != nil || len(expected) != sha256.Size {
		return fmt.Errorf("invalid SHA256 file")
	}
	got := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(got[:], expected) != 1 {
		return fmt.Errorf("SHA256 mismatch")
	}
	return nil
}

func cliExtractBinary(archive []byte, dir string) (string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var tempName string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if filepath.Base(filepath.Clean(hdr.Name)) != "noctra-ui" || (hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA) {
			continue
		}
		if hdr.Size <= 0 || hdr.Size > panelUpdateBinLimit {
			return "", fmt.Errorf("invalid binary size")
		}
		if tempName != "" {
			return "", fmt.Errorf("archive contains multiple binaries")
		}
		f, err := os.CreateTemp(dir, ".noctra-ui-cli-update-*")
		if err != nil {
			return "", err
		}
		tempName = f.Name()
		if _, err := io.CopyN(f, tr, hdr.Size); err != nil {
			_ = f.Close()
			_ = os.Remove(tempName)
			return "", err
		}
		if err := f.Chmod(0o755); err != nil {
			_ = f.Close()
			_ = os.Remove(tempName)
			return "", err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(tempName)
			return "", err
		}
	}
	if tempName == "" {
		return "", fmt.Errorf("archive does not contain noctra-ui")
	}
	if err := cliValidateELF(tempName); err != nil {
		_ = os.Remove(tempName)
		return "", err
	}
	return tempName, nil
}

func cliValidateELF(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded binary is not ELF: %w", err)
	}
	defer f.Close()
	want := elf.EM_X86_64
	if runtime.GOARCH == "arm64" {
		want = elf.EM_AARCH64
	}
	if f.Machine != want {
		return fmt.Errorf("downloaded binary has wrong architecture: %s", f.Machine)
	}
	return nil
}

func cliCopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, 0o755)
}
func cliVersionParts(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "mita ")
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	fields := strings.Split(v, ".")
	out := make([]int, 0, len(fields))
	for _, field := range fields {
		n := 0
		for _, r := range field {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out = append(out, n)
	}
	return out
}

func cliVersionNewer(latest, current string) bool {
	a, b := cliVersionParts(latest), cliVersionParts(current)
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func cliFindAsset(release *cliPanelRelease, name string) (cliPanelAsset, bool) {
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return cliPanelAsset{}, false
}

func cliReleaseCommit(body string) string {
	re := regexp.MustCompile(`(?i)commit[:\s]+` + "`?" + `([0-9a-f]{7,40})`)
	if m := re.FindStringSubmatch(body); len(m) == 2 {
		return strings.ToLower(m[1])
	}
	return ""
}

func cliBetaCommit(version string) string {
	if i := strings.Index(version, "-beta."); i >= 0 {
		return strings.TrimSpace(version[i+len("-beta."):])
	}
	return ""
}

func cliSameCommit(a, b string) bool {
	a, b = strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	if len(a) < len(b) {
		a, b = b, a
	}
	return strings.HasPrefix(a, b)
}

func cliStableUpdateAvailable(latest, current string) bool {
	if cliVersionNewer(latest, current) {
		return true
	}
	if strings.Contains(current, "-beta") || strings.Contains(current, "-dev") {
		return strings.HasPrefix(current, latest+"-")
	}
	return false
}

func updatePanelToLatest(ctx context.Context, channel string) error {
	release, err := cliFetchPanelRelease(ctx, channel)
	if err != nil {
		return err
	}
	latest := release.TagName
	target := latest
	if channel == "beta" {
		commit := cliReleaseCommit(release.Body)
		if commit == "" {
			return fmt.Errorf("beta release does not contain a commit")
		}
		if currentCommit := cliBetaCommit(config.Version); currentCommit != "" && cliSameCommit(currentCommit, commit) {
			fmt.Printf("Панель уже актуальна / panel is up to date: %s\n", config.Version)
			return nil
		}
		if len(commit) > 7 {
			commit = commit[:7]
		}
		target = "beta · " + commit
	} else if !cliStableUpdateAvailable(latest, config.Version) {
		fmt.Printf("Панель уже актуальна / panel is up to date: %s\n", config.Version)
		return nil
	}
	assetName, err := cliPanelAssetName()
	if err != nil {
		return err
	}
	asset, ok := cliFindAsset(release, assetName)
	if !ok {
		return fmt.Errorf("release %s has no asset %s", latest, assetName)
	}
	shaAsset, ok := cliFindAsset(release, assetName+".sha256")
	if !ok {
		return fmt.Errorf("release %s has no SHA256 for %s", latest, assetName)
	}
	archive, err := cliFetchBytes(ctx, asset.BrowserDownloadURL, panelUpdateAssetLimit)
	if err != nil {
		return err
	}
	checksum, err := cliFetchBytes(ctx, shaAsset.BrowserDownloadURL, 16<<10)
	if err != nil {
		return err
	}
	if err := cliVerifySHA(archive, checksum); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	if exe, err = filepath.Abs(exe); err != nil {
		return err
	}
	temp, err := cliExtractBinary(archive, filepath.Dir(exe))
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	backup := exe + ".bak"
	if err := cliCopyFile(exe, backup); err != nil {
		return fmt.Errorf("backup current binary: %w", err)
	}
	if err := os.Rename(temp, exe); err != nil {
		return fmt.Errorf("replace binary: %w", err)
	}
	if err := exec.Command("systemctl", "restart", serviceName).Run(); err != nil {
		return fmt.Errorf("binary installed, restart failed: %w", err)
	}
	fmt.Printf("Панель обновлена / panel updated: %s → %s\n", config.Version, target)
	return nil
}

func updateMieruToLatest(ctx context.Context) error {
	latest, err := mita.LatestVersion(ctx)
	if err != nil {
		return err
	}
	installed := strings.TrimPrefix(strings.TrimSpace(mita.InstalledVersion(ctx, "")), "mita ")
	if installed != "" && !cliVersionNewer(latest, installed) {
		fmt.Printf("mieru уже актуален / mieru is up to date: %s\n", installed)
		return nil
	}
	fmt.Printf("Обновляю mieru / updating mieru: %s → %s\n", installed, latest)
	if err := mita.InstallMita(ctx, mita.InstallOptions{
		Version: latest,
		Log: func(format string, args ...any) {
			fmt.Printf("  "+format+"\n", args...)
		},
	}); err != nil {
		return err
	}
	fmt.Printf("mieru обновлён / mieru updated: %s\n", latest)
	return nil
}

func updateAllToLatest(ctx context.Context, channel string) error {
	var firstErr error
	if err := updatePanelToLatest(ctx, channel); err != nil {
		firstErr = err
		fmt.Printf("Ошибка обновления панели / panel update error: %v\n", err)
	}
	if err := updateMieruToLatest(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func resolveUpdateBackupPassword(r *bufio.Reader) (string, bool, bool) {
	password, stored, err := storedBackupPassword()
	if err != nil {
		fmt.Printf("Не удалось прочитать настройки бэкапа / cannot read backup settings: %v\n", err)
		return "", false, false
	}
	if stored {
		fmt.Println("Для резервной копии будет использован пароль, заданный ранее в панели.")
		fmt.Println("The backup password previously configured in the panel will be used.")
		return password, true, true
	}
	fmt.Println("Пароль для резервной копии в панели ещё не задан.")
	fmt.Println("No backup password is configured in the panel yet.")
	password, err = readPassword(r, "Введите пароль для резервной копии / Enter backup password: ")
	if err != nil || password == "" {
		fmt.Println("Обновление отменено / update cancelled")
		return "", false, false
	}
	if len(password) < 8 {
		fmt.Println("Пароль должен быть не короче 8 символов / password must be at least 8 characters")
		return "", false, false
	}
	return password, false, true
}

func runUpdateWithBackup(r *bufio.Reader, action func(context.Context) error) {
	password, stored, ok := resolveUpdateBackupPassword(r)
	if !ok {
		return
	}
	file, err := createPreUpdateBackup(password)
	if err != nil {
		fmt.Printf("Не удалось создать резервную копию / cannot create backup: %v\n", err)
		fmt.Println("Обновление отменено / update cancelled")
		return
	}
	if !stored {
		if err := saveBackupPassword(password); err != nil {
			fmt.Printf("Предупреждение: не удалось сохранить пароль в панели / warning: could not save backup password: %v\n", err)
		} else {
			fmt.Println("Пароль сохранён в панели для будущих копий / backup password saved in the panel")
		}
	}
	fmt.Printf("Резервная копия создана / backup created: %s\n", file.Path)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	updateErr := action(ctx)
	if updateErr != nil {
		fmt.Printf("Ошибка обновления / update error: %v\n", updateErr)
	}
	fmt.Printf("Резервная копия на сервере / backup on server: %s\n", file.Path)
}

func choosePanelChannel(r *bufio.Reader) (string, menuNav) {
	for {
		fmt.Println()
		fmt.Println("Канал обновления панели / Panel update channel:")
		fmt.Println("  1) Стабильная / Stable")
		fmt.Println("  2) Бета / Beta")
		fmt.Println("  3) Назад / Back")
		fmt.Println("  0) Выход / Exit")
		choice, err := readLine(r, "Выбор / choice [1]: ")
		if err != nil {
			return "", menuNavExit
		}
		switch strings.ToLower(strings.TrimSpace(choice)) {
		case "", "1", "stable", "s", "стабильная", "стабильно", "с":
			return "stable", menuNavNone
		case "2", "beta", "b", "бета", "б":
			return "beta", menuNavNone
		case "3", "back", "назад":
			return "", menuNavBack
		case "0", "q":
			return "", menuNavExit
		default:
			fmt.Println("Неверный выбор / Invalid choice")
		}
	}
}

func channelLabel(channel string) string {
	if channel == "beta" {
		return "бета"
	}
	return "стабильная"
}

func activeCascadeNames() []string {
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		return nil
	}
	defer st.Close()
	list, err := st.ListCascades()
	if err != nil {
		return nil
	}
	var names []string
	for _, c := range list {
		if c.Enabled {
			names = append(names, c.Name)
		}
	}
	return names
}

func confirmCascadeUpdate(r *bufio.Reader) bool {
	names := activeCascadeNames()
	if len(names) == 0 {
		return true
	}
	fmt.Println()
	fmt.Println("ВНИМАНИЕ: на сервере включён каскад: " + strings.Join(names, ", "))
	fmt.Println("Обновление mieru разорвёт активные соединения. Если этот сервер используется как выход")
	fmt.Println("другими панелями Noctra, их каскады тоже могут отвалиться.")
	fmt.Println("Сначала обновите выходные серверы B, затем входной A.")
	fmt.Println()
	fmt.Println("WARNING: an active cascade exists on this server: " + strings.Join(names, ", "))
	fmt.Println("A mieru update drops active connections. If other Noctra panels use this server as an")
	fmt.Println("exit, their cascades may drop too. Update exit servers B first, then entry server A.")
	fmt.Println()
	return confirm(r, "Продолжить обновление? / Continue with the update? [y/N]: ")
}

func updateMenu(r *bufio.Reader) menuNav {
	for {
		fmt.Println()
		fmt.Println("Обновить / Update")
		fmt.Println("  1) Обновить панель Noctra UI до последней версии / Update panel to the latest version")
		fmt.Println("  2) Обновить mieru-proxy до последней версии / Update mieru-proxy to the latest version")
		fmt.Println("  3) Обновить всё / Update everything")
		fmt.Println("  4) Назад / Back")
		fmt.Println("  0) Выход / Exit")
		choice, err := readLine(r, "> ")
		if err != nil {
			return menuNavExit
		}
		choice = strings.ToLower(strings.TrimSpace(choice))
		switch choice {
		case "0", "q":
			return menuNavExit
		case "4", "back", "назад":
			return menuNavBack
		}
		switch choice {
		case "1":
			channel, nav := choosePanelChannel(r)
			if nav == menuNavBack {
				continue
			}
			if nav == menuNavExit {
				return menuNavExit
			}
			if !confirmCascadeUpdate(r) {
				continue
			}
			runUpdateWithBackup(r, func(ctx context.Context) error { return updatePanelToLatest(ctx, channel) })
		case "2":
			fmt.Println("mieru обновляется только по стабильному каналу / mieru uses the stable channel only.")
			if !confirmCascadeUpdate(r) {
				continue
			}
			runUpdateWithBackup(r, updateMieruToLatest)
		case "3":
			channel, nav := choosePanelChannel(r)
			if nav == menuNavBack {
				continue
			}
			if nav == menuNavExit {
				return menuNavExit
			}
			fmt.Printf("Будут обновлены панель Noctra UI (канал: %s) и mieru-proxy (стабильная версия).\n", channelLabel(channel))
			fmt.Printf("Both the Noctra UI panel (%s channel) and mieru-proxy (stable) will be updated.\n", channel)
			if !confirmCascadeUpdate(r) {
				continue
			}
			runUpdateWithBackup(r, func(ctx context.Context) error { return updateAllToLatest(ctx, channel) })
		default:
			fmt.Println("Неверный выбор / Invalid choice")
		}
	}
}
