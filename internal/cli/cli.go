// Package cli implements the interactive management menu shown when the
// noctra-ui binary is started without server arguments on a terminal.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/lockfile"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const (
	serviceName = "noctra-ui"
	unitPath    = "/etc/systemd/system/noctra-ui.service"
	dataDir     = "/etc/noctra-ui"
	binaryPath  = "/usr/local/bin/noctra-ui"
)

type menuNav int

const (
	menuNavNone menuNav = iota
	menuNavBack
	menuNavExit
)

type accessInfo struct {
	URL            string
	Listen         string
	DataDir        string
	TLSCert        string
	TLSSelfSigned  bool
	Unit           string
	Version        string
	AdminTxt       string
	AdminLogin     string
	AdminPassword  string
	PasswordStored bool
	PasswordError  string
}

func IsInteractive() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func Run() error {
	if os.Geteuid() != 0 {
		fmt.Println("Запустите меню от root / Run this menu as root: sudo noctra-ui")
		return nil
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		fmt.Println("systemctl not found: management menu is available on Linux with systemd")
		return nil
	}
	lock, lockErr := lockfile.Acquire(filepath.Join(dataDir, "operation.lock"))
	if lockErr == nil {
		defer lock.Release()
	} else if errors.Is(lockErr, lockfile.ErrLocked) {
		fmt.Println("Другая операция Noctra UI уже выполняется / another Noctra UI operation is already running")
		return nil
	}
	reader := bufio.NewReader(os.Stdin)
	for {
		printMenu()
		choice, err := readLine(reader, "> ")
		if err != nil {
			return nil
		}
		switch choice {
		case "1":
			printStatus()
		case "2":
			if confirm(reader, "Остановить Noctra UI? / Stop Noctra UI? [y/N]: ") {
				runService("stop", "Служба остановлена / Service stopped")
			}
		case "3":
			runService("restart", "Служба перезапущена / Service restarted")
		case "4":
			runService("start", "Служба запущена / Service started")
		case "5":
			printAccess()
		case "6":
			if fullUninstall(reader) {
				return nil
			}
		case "7":
			resetAdminPassword(reader)
		case "8":
			if backupMenu(reader) == menuNavExit {
				return nil
			}
		case "9":
			reinstallPanel(reader)
		case "10":
			if updateMenu(reader) == menuNavExit {
				return nil
			}
		case "11":
			if confirm(reader, "Отключить 2FA для администратора? / Disable 2FA for the administrator? [y/N]: ") {
				resetAdminTOTP()
			}
		case "0", "q", "Q":
			return nil
		default:
			fmt.Println("Неверный выбор / Invalid choice")
		}
	}
}

func printMenu() {
	fmt.Println()
	fmt.Println(cyan(bold("Noctra UI")) + dim(" — управление / management"))
	rows := [][2]string{
		{"1", "Проверить статус службы / Service status"},
		{"2", "Остановить / Stop"},
		{"3", "Перезапустить / Restart"},
		{"4", "Запустить / Start"},
		{"5", "Параметры доступа / Access details"},
		{"6", "Полное удаление / Full uninstall"},
		{"7", "Сбросить пароль администратора / Reset admin password"},
		{"8", "Бэкапы / Backups"},
		{"9", "Переустановить панель / Reinstall panel"},
		{"10", "Обновить / Update"},
		{"11", "Сбросить 2FA / Reset 2FA"},
		{"0", "Выход / Exit"},
	}
	for _, row := range rows {
		fmt.Printf("  %s %s\n", cyan(fmt.Sprintf("%2s)", row[0])), row[1])
	}
}

func readLine(r *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	line, err := r.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func confirm(r *bufio.Reader, prompt string) bool {
	answer, err := readLine(r, prompt)
	if err != nil {
		return false
	}
	answer = strings.ToLower(answer)
	return answer == "y" || answer == "yes" || answer == "д" || answer == "да"
}

func serviceActive() bool {
	return exec.Command("systemctl", "is-active", "--quiet", serviceName).Run() == nil
}

func printStatus() {
	fmt.Printf("%s %s\n", bold("Служба / service:"), serviceName)
	if serviceActive() {
		fmt.Printf("%s %s\n", bold("Состояние / state:"), green("active (running)"))
	} else {
		fmt.Printf("%s %s\n", bold("Состояние / state:"), red("inactive"))
	}
	cmd := exec.Command("systemctl", "--no-pager", "--lines=8", "status", serviceName)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
}

func runService(action, success string) {
	cmd := exec.Command("systemctl", action, serviceName)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Printf("%s %v\n", red("Ошибка / error:"), err)
		return
	}
	fmt.Println(green(success))
	if action == "start" || action == "restart" {
		printStatus()
	}
}

func readUnit() string {
	b, err := os.ReadFile(unitPath)
	if err != nil {
		return ""
	}
	return string(b)
}

func flagValue(fields []string, name string) string {
	for i, field := range fields {
		if field == name && i+1 < len(fields) {
			return strings.Trim(fields[i+1], `"'`)
		}
		if strings.HasPrefix(field, name+"=") {
			return strings.Trim(strings.TrimPrefix(field, name+"="), `"'`)
		}
	}
	return ""
}

func loadStoredPassword(dataDir string) (login, password string, stored bool, err error) {
	key, err := cryptox.LoadOrCreateKey(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return "", "", false, err
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		return "", "", false, err
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		return "", "", false, err
	}
	admin, err := st.AdminByID(1)
	if err != nil {
		return "", "", false, err
	}
	if admin != nil {
		login = admin.Username
	}
	enc, ok, err := st.GetSetting(store.AdminPasswordEncKey)
	if err != nil || !ok || enc == "" {
		return login, "", false, err
	}
	plain, err := cryptox.Decrypt(key, enc)
	if err != nil {
		return login, "", false, err
	}
	return login, plain, true, nil
}

func accessDetails() accessInfo {
	info := accessInfo{
		DataDir: dataDir,
		Unit:    unitPath,
		Version: config.Version,
		TLSCert: "/etc/noctra-ui/tls/panel.crt",
	}
	unit := readUnit()
	if unit == "" {
		return info
	}
	for _, line := range strings.Split(unit, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "ExecStart=") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "ExecStart="))
		info.Listen = flagValue(fields, "--addr")
		info.URL = flagValue(fields, "--panel-url")
		if v := flagValue(fields, "--data-dir"); v != "" {
			info.DataDir = v
		}
		if v := flagValue(fields, "--tls-cert"); v != "" {
			info.TLSCert = v
		}
		break
	}
	if info.URL == "" {
		scheme := "http"
		if _, err := os.Stat(info.TLSCert); err == nil {
			scheme = "https"
		}
		host := "127.0.0.1"
		if info.Listen != "" && !strings.HasPrefix(info.Listen, "0.0.0.0:") && !strings.HasPrefix(info.Listen, ":") {
			host = info.Listen
		}
		if info.Listen != "" {
			_, port, ok := strings.Cut(info.Listen, ":")
			if ok {
				host = host + ":" + port
			}
		}
		info.URL = scheme + "://" + host
	}
	info.TLSSelfSigned = certSelfSigned(info.TLSCert)
	if b, err := os.ReadFile(info.DataDir + "/initial_admin.txt"); err == nil {
		info.AdminTxt = string(b)
	}
	login, password, stored, err := loadStoredPassword(info.DataDir)
	info.AdminLogin, info.AdminPassword, info.PasswordStored = login, password, stored
	if err != nil {
		info.PasswordError = err.Error()
	}
	return info
}

func printAccess() {
	info := accessDetails()
	fmt.Println()
	fmt.Println(cyan(bold("Параметры доступа / Access details")))
	fmt.Printf("  %-9s %s\n", "URL:", cyan(info.URL))
	fmt.Printf("  %-9s %s\n", "Listen:", info.Listen)
	fmt.Printf("  %-9s %s\n", "Data:", info.DataDir)
	tls := info.TLSCert
	if info.TLSSelfSigned {
		tls += " " + yellow("(самоподписанный / self-signed: браузер покажет предупреждение, PWA не установится)")
	}
	fmt.Printf("  %-9s %s\n", "TLS:", tls)
	fmt.Printf("  %-9s %s\n", "Version:", info.Version)
	if info.PasswordStored {
		fmt.Println("  Credentials (current):")
		if info.AdminLogin != "" {
			fmt.Printf("    login: %s\n", info.AdminLogin)
		}
		fmt.Printf("    password: %s\n", info.AdminPassword)
	} else if info.AdminTxt != "" {
		fmt.Println("  Credentials from initial_admin.txt (may be stale):")
		for _, line := range strings.Split(strings.TrimRight(info.AdminTxt, "\n"), "\n") {
			fmt.Printf("    %s\n", line)
		}
		fmt.Println("  Актуальный пароль недоступен: он был изменён до включения хранения.")
		fmt.Println("  Нажмите 7, чтобы сбросить его на новый. / Press 7 to reset it.")
	} else {
		fmt.Println("  Credentials: /etc/noctra-ui/initial_admin.txt not found")
		fmt.Println("  Нажмите 7, чтобы задать новый пароль. / Press 7 to set a new password.")
	}
	if info.PasswordError != "" {
		fmt.Printf("  Password storage error: %s\n", info.PasswordError)
	}
	if serviceActive() {
		fmt.Printf("  %-9s %s\n", "Service:", green("active"))
	} else {
		fmt.Printf("  %-9s %s\n", "Service:", red("inactive"))
	}
}

// certSelfSigned reports whether the panel certificate is self-signed (issuer
// equals subject). It is best-effort: openssl may be absent.
func certSelfSigned(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	out, err := exec.Command("openssl", "x509", "-in", path, "-noout", "-issuer", "-subject").Output()
	if err != nil {
		return false
	}
	var issuer, subject string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "issuer=") {
			issuer = strings.TrimSpace(strings.TrimPrefix(line, "issuer="))
		}
		if strings.HasPrefix(line, "subject=") {
			subject = strings.TrimSpace(strings.TrimPrefix(line, "subject="))
		}
	}
	return issuer != "" && issuer == subject
}

func resetAdminPassword(r *bufio.Reader) bool {
	if !confirm(r, "Сбросить пароль администратора? / Reset the administrator password? [y/N]: ") {
		return false
	}
	key, err := cryptox.LoadOrCreateKey(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		fmt.Printf("Ошибка ключа / key error: %v\n", err)
		return false
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		fmt.Printf("Ошибка базы / database error: %v\n", err)
		return false
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		fmt.Printf("Ошибка миграции / migration error: %v\n", err)
		return false
	}
	admin, err := st.AdminByID(1)
	if err != nil || admin == nil {
		fmt.Println("Администратор не найден / administrator not found")
		return false
	}
	password := cryptox.RandomPassword(18)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		fmt.Printf("Ошибка хеша / hash error: %v\n", err)
		return false
	}
	enc, err := cryptox.Encrypt(key, password)
	if err != nil {
		fmt.Printf("Ошибка шифрования / encryption error: %v\n", err)
		return false
	}
	if err := st.UpdateAdminPassword(admin.ID, string(hash), false); err != nil {
		fmt.Printf("Ошибка сохранения пароля / password update error: %v\n", err)
		return false
	}
	if err := st.SetSetting(store.AdminPasswordEncKey, enc); err != nil {
		fmt.Printf("Ошибка сохранения копии / password storage error: %v\n", err)
		return false
	}
	_ = st.DeleteAdminSessions(admin.ID, "")
	fmt.Println("Пароль администратора сброшен / administrator password reset:")
	fmt.Printf("  login:    %s\n", admin.Username)
	fmt.Printf("  password: %s\n", password)
	return true
}

func resetAdminTOTP() bool {
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		fmt.Printf("Ошибка базы / database error: %v\n", err)
		return false
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		fmt.Printf("Ошибка миграции / migration error: %v\n", err)
		return false
	}
	admin, err := st.AdminByID(1)
	if err != nil || admin == nil {
		fmt.Println("Администратор не найден / administrator not found")
		return false
	}
	if err := st.ClearAdminTOTP(admin.ID); err != nil {
		fmt.Printf("Ошибка сброса 2FA / reset error: %v\n", err)
		return false
	}
	_ = st.DeleteAdminSessions(admin.ID, "")
	_ = st.SetSetting("require_2fa", "off")
	_ = st.Audit(admin.Username, "totp_reset_cli", "", "cli")
	fmt.Println("2FA отключена. Войдите по паролю. / 2FA disabled. Sign in with the password.")
	return true
}

func fullUninstall(r *bufio.Reader) bool {
	fmt.Println()
	fmt.Println("ВНИМАНИЕ! / WARNING!")
	fmt.Println("Будут удалены служба Noctra UI, бинарник и каталог /etc/noctra-ui.")
	fmt.Println("Пользователи, настройки, TLS-сертификаты и история панели будут удалены.")
	fmt.Println("Пакет mita/mieru и его конфигурация НЕ удаляются.")
	fmt.Println("The Noctra UI service, binary and /etc/noctra-ui will be deleted.")
	fmt.Println("mita/mieru and its configuration are NOT removed.")
	answer, err := readLine(r, "Введите DELETE или УДАЛИТЬ для подтверждения / type DELETE to confirm: ")
	if err != nil {
		return false
	}
	if answer != "DELETE" && answer != "УДАЛИТЬ" && answer != "delete" && answer != "удалить" {
		fmt.Println("Удаление отменено / Uninstall cancelled")
		return false
	}
	fmt.Println("Останавливаю службу / stopping service…")
	_ = exec.Command("systemctl", "stop", serviceName).Run()
	_ = exec.Command("systemctl", "disable", serviceName).Run()
	_ = os.Remove(unitPath)
	_ = os.Remove("/etc/letsencrypt/renewal-hooks/deploy/noctra-ui.sh")
	_ = exec.Command("systemctl", "daemon-reload").Run()
	if err := os.RemoveAll(dataDir); err != nil {
		fmt.Printf("Не удалось удалить %s: %v / failed to remove data: %v\n", dataDir, err, err)
		return false
	}
	if err := os.Remove(binaryPath); err != nil && !os.IsNotExist(err) {
		fmt.Printf("Не удалось удалить %s: %v / failed to remove binary: %v\n", binaryPath, err, err)
		return false
	}
	fmt.Println("Noctra UI полностью удалён / Noctra UI removed.")
	fmt.Println("mita/mieru не изменялся / untouched.")
	return true
}

func loadBackupPassword() string {
	key, err := cryptox.LoadOrCreateKey(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return ""
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		return ""
	}
	defer st.Close()
	enc, ok, err := st.GetSetting("backup_password_enc")
	if err != nil || !ok || enc == "" {
		return ""
	}
	plain, err := cryptox.Decrypt(key, enc)
	if err != nil {
		return ""
	}
	return plain
}

func readPassword(r *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	hide := exec.Command("stty", "-echo")
	hide.Stdin = os.Stdin
	_ = hide.Run()
	line, err := r.ReadString('\n')
	show := exec.Command("stty", "echo")
	show.Stdin = os.Stdin
	_ = show.Run()
	fmt.Println()
	return strings.TrimSpace(line), err
}

func storedBackupPassword() (string, bool, error) {
	key, err := cryptox.LoadOrCreateKey(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return "", false, err
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		return "", false, err
	}
	defer st.Close()
	enc, ok, err := st.GetSetting("backup_password_enc")
	if err != nil {
		return "", false, err
	}
	if !ok || enc == "" {
		return "", false, nil
	}
	plain, err := cryptox.Decrypt(key, enc)
	if err != nil {
		return "", false, err
	}
	return plain, true, nil
}

func saveBackupPassword(password string) error {
	key, err := cryptox.LoadOrCreateKey(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	enc, err := cryptox.Encrypt(key, password)
	if err != nil {
		return err
	}
	return st.SetSetting("backup_password_enc", enc)
}

func createPreUpdateBackup(password string) (backup.FileInfo, error) {
	key, err := cryptox.LoadOrCreateKey(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return backup.FileInfo{}, err
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		return backup.FileInfo{}, err
	}
	defer st.Close()
	m := backup.NewManager(backup.DefaultRoot, dataDir, config.Version)
	file, err := m.Create(st, key, password, backup.TypePreUpdate)
	if err != nil {
		return backup.FileInfo{}, err
	}
	_ = m.Prune(backup.TypePreUpdate, 3)
	return file, nil
}

func reinstallPanelBinary() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.Open(self)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(binaryPath), ".noctra-ui-reinstall-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, binaryPath); err != nil {
		return err
	}
	success = true
	if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %w", err)
	}
	if err := exec.Command("systemctl", "restart", serviceName).Run(); err != nil {
		return fmt.Errorf("systemctl restart %s: %w", serviceName, err)
	}
	fmt.Println("Бинарник переустановлен, служба перезапущена / binary reinstalled, service restarted")
	return nil
}

func reinstallPanel(r *bufio.Reader) {
	fmt.Println()
	fmt.Println("Переустановить панель / Reinstall panel")
	password, stored, err := storedBackupPassword()
	if err != nil {
		fmt.Printf("Не удалось прочитать настройки бэкапа / cannot read backup settings: %v\n", err)
		return
	}
	if stored {
		fmt.Println("Для резервной копии будет использован пароль, заданный ранее в панели.")
		fmt.Println("The backup password previously configured in the panel will be used.")
	} else {
		fmt.Println("Пароль для резервной копии в панели ещё не задан.")
		fmt.Println("No backup password is configured in the panel yet.")
		password, err = readPassword(r, "Введите пароль для резервной копии / Enter backup password: ")
		if err != nil || password == "" {
			fmt.Println("Переустановка отменена / reinstall cancelled")
			return
		}
		if len(password) < 8 {
			fmt.Println("Пароль должен быть не короче 8 символов / password must be at least 8 characters")
			return
		}
	}
	file, err := createPreUpdateBackup(password)
	if err != nil {
		fmt.Printf("Не удалось создать резервную копию / cannot create backup: %v\n", err)
		fmt.Println("Переустановка отменена / reinstall cancelled")
		return
	}
	fmt.Printf("Резервная копия создана / backup created: %s\n", file.Path)
	if !stored {
		if err := saveBackupPassword(password); err != nil {
			fmt.Printf("Предупреждение: не удалось сохранить пароль в панели / warning: could not save backup password: %v\n", err)
		} else {
			fmt.Println("Пароль сохранён в панели для будущих копий / backup password saved in the panel")
		}
	}
	if !confirm(r, "Переустановить панель сейчас? / Reinstall the panel now? [y/N]: ") {
		fmt.Println("Переустановка отменена / reinstall cancelled")
		return
	}
	if err := reinstallPanelBinary(); err != nil {
		fmt.Printf("Ошибка переустановки / reinstall error: %v\n", err)
		fmt.Println("Данные и резервная копия сохранены / data and backup are preserved")
		return
	}
}

func backupMenu(r *bufio.Reader) menuNav {
	m := backup.NewManager(backup.DefaultRoot, dataDir, config.Version)
	for {
		fmt.Println()
		fmt.Println("Бэкапы / Backups")
		fmt.Println("  1) Создать бэкап на сервере / Create on server")
		fmt.Println("  2) Список и пути для scp / List and paths")
		fmt.Println("  3) Восстановить из файла / Restore from file")
		fmt.Println("  4) Удалить бэкап / Delete")
		fmt.Println("  5) Расписание / Schedule")
		fmt.Println("  6) Бэкап перед обновлением вкл/выкл / Pre-update backup")
		fmt.Println("  7) Назад / Back")
		fmt.Println("  0) Выход / Exit")
		choice, err := readLine(r, "> ")
		if err != nil {
			return menuNavExit
		}
		choice = strings.ToLower(strings.TrimSpace(choice))
		switch choice {
		case "0", "q":
			return menuNavExit
		case "7", "back", "назад":
			return menuNavBack
		}
		switch choice {
		case "1":
			password := loadBackupPassword()
			if password == "" {
				fmt.Println("Пароль бэкапа не задан. Задайте его в панели: Резервные копии.")
				continue
			}
			st, err := store.Open(filepath.Join(dataDir, "panel.db"))
			if err != nil {
				fmt.Printf("Ошибка базы / database error: %v\n", err)
				continue
			}
			file, err := m.Create(st, nil, password, backup.TypeManual)
			st.Close()
			if err != nil {
				fmt.Printf("Ошибка бэкапа / backup error: %v\n", err)
				continue
			}
			fmt.Printf("Создан / created: %s\n  %s\n", file.Name, file.Path)
		case "2":
			for _, kind := range []string{backup.TypeManual, backup.TypeScheduled, backup.TypePreUpdate} {
				files, _ := m.List(kind)
				fmt.Printf("\n[%s]\n", kind)
				if len(files) == 0 {
					fmt.Println("  (пусто / empty)")
				}
				for _, file := range files {
					fmt.Printf("  %s  %8d B  %s\n", file.CreatedAt.Local().Format("02.01.2006 15:04"), file.Size, file.Path)
				}
			}
		case "3":
			path, err := readLine(r, "Путь к архиву / archive path: ")
			if err != nil || path == "" {
				continue
			}
			password, err := readLine(r, "Пароль архива / archive password: ")
			if err != nil || password == "" {
				continue
			}
			baseURL, err := readLine(r, "Новый URL панели / new panel URL (Enter = не менять): ")
			if err != nil {
				continue
			}
			if !confirm(r, "Восстановить и перезапустить панель? / Restore and restart? [y/N]: ") {
				continue
			}
			pwFile, err := os.CreateTemp("", "noctra-cli-restore-*")
			if err != nil {
				fmt.Printf("Ошибка / error: %v\n", err)
				continue
			}
			pwPath := pwFile.Name()
			_ = pwFile.Chmod(0o600)
			_, _ = pwFile.WriteString(password)
			_ = pwFile.Close()
			manifest, err := backup.RestoreWithService(backup.RestoreOptions{
				Archive: path, PasswordFile: pwPath, BaseURL: baseURL,
				DataDir: dataDir, Root: backup.DefaultRoot, StopService: true,
			})
			_ = os.Remove(pwPath)
			if err != nil {
				fmt.Printf("Ошибка восстановления / restore error: %v\n", err)
				continue
			}
			fmt.Printf("Восстановлено / restored: %s (%s)\n", manifest.CreatedAt, manifest.AppVersion)
		case "4":
			kind, _ := readLine(r, "Тип (manual/scheduled/pre-update): ")
			name, _ := readLine(r, "Имя файла / file name: ")
			if err := m.Remove(kind, name); err != nil {
				fmt.Printf("Ошибка / error: %v\n", err)
				continue
			}
			fmt.Println("Удалено / deleted")
		case "5":
			if backupScheduleMenu(r) == menuNavExit {
				return menuNavExit
			}
		case "6":
			answer, _ := readLine(r, "Включить бэкап перед обновлением? / enable? [y/N]: ")
			value := "off"
			if strings.EqualFold(strings.TrimSpace(answer), "y") || strings.EqualFold(strings.TrimSpace(answer), "yes") {
				value = "on"
			}
			st, err := store.Open(filepath.Join(dataDir, "panel.db"))
			if err != nil {
				fmt.Printf("Ошибка / error: %v\n", err)
				continue
			}
			err = st.SetSetting("backup_preupdate", value)
			st.Close()
			if err != nil {
				fmt.Printf("Ошибка / error: %v\n", err)
			} else {
				fmt.Printf("Бэкап перед обновлением: %s\n", value)
			}
		default:
			fmt.Println("Неверный выбор / Invalid choice")
		}
	}
}

func backupScheduleMenu(r *bufio.Reader) menuNav {
	for {
		fmt.Println()
		fmt.Println("Расписание бэкапов / Backup schedule")
		fmt.Println("  1) Выключено / off")
		fmt.Println("  2) Каждый день / daily")
		fmt.Println("  3) Каждые 72 часа / every 3 days")
		fmt.Println("  4) Каждую неделю / weekly")
		fmt.Println("  5) Каждый месяц / monthly")
		fmt.Println("  6) Назад / Back")
		fmt.Println("  0) Выход / Exit")
		answer, err := readLine(r, "Выбор / choice: ")
		if err != nil {
			return menuNavExit
		}
		var schedule string
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "1", "off", "выключено":
			schedule = backup.ScheduleOff
		case "2", "daily", "день":
			schedule = backup.ScheduleDaily
		case "3", "3days", "72":
			schedule = backup.Schedule3Days
		case "4", "weekly", "неделя":
			schedule = backup.ScheduleWeekly
		case "5", "monthly", "месяц":
			schedule = backup.ScheduleMonthly
		case "6", "back", "назад":
			return menuNavBack
		case "0", "q":
			return menuNavExit
		default:
			fmt.Println("Неверный выбор / Invalid choice")
			continue
		}
		st, err := store.Open(filepath.Join(dataDir, "panel.db"))
		if err != nil {
			fmt.Printf("Ошибка / error: %v\n", err)
			continue
		}
		err = st.SetSetting("backup_schedule", schedule)
		closeErr := st.Close()
		if err != nil {
			fmt.Printf("Ошибка / error: %v\n", err)
			continue
		}
		if closeErr != nil {
			fmt.Printf("Ошибка / error: %v\n", closeErr)
			continue
		}
		fmt.Printf("Расписание / schedule: %s (запуск после 04:00 по времени сервера)\n", schedule)
		return menuNavBack
	}
}
