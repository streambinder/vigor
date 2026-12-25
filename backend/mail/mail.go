// Package mail sends the two authentication mails, verification
// and password reset, through a transactional provider. Content
// is fixed per language; no user-controlled text enters a mail.
package mail

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"net/url"
	"os"
	"strings"
)

// Purpose names the two authentication mails.
type Purpose string

const (
	PurposeVerify Purpose = "verify"
	PurposeReset  Purpose = "reset"
)

// Config is the mail configuration from the environment. Values
// live in the deploy secret store, never in the repository.
type Config struct {
	Provider      string
	APIKey        string
	From          string
	ReplyTo       string
	WebhookSecret string
	HashKey       string
	KillSwitch    bool
	FrontendURL   string
}

// ErrNotConfigured reports absent or invalid mail configuration.
// The message names variable classes, never values.
var ErrNotConfigured = errors.New("mail not configured")

// parseBoolEnv reads one boolean environment variable strictly:
// empty and the false spellings are false, the true spellings
// are true, and anything else is an error that names the
// variable, never the value.
func parseBoolEnv(name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "", "0", "false", "no":
		return false, nil
	case "1", "true", "yes":
		return true, nil
	default:
		return false, fmt.Errorf("%w: %s", ErrNotConfigured, name)
	}
}

// State is the derived mail configuration state. Enabled is
// true only when every mandatory variable is present and
// valid. Partial is true when at least one mail-specific
// variable is set but the mandatory set is incomplete or
// invalid; a lone FRONTEND_URL is not partial, because that
// variable exists for other features. Invalid names the
// missing or invalid variable classes, never values, and is
// empty in the expected unconfigured state.
type State struct {
	Enabled           bool
	Partial           bool
	Invalid           []string
	KillSwitchInvalid bool
}

// Enabled reports whether authentication mail is enabled. The
// state derives from the mandatory environment variables
// alone; there is no separate gate variable. The kill switch
// is not part of this state: it stops sends without closing
// the surface.
func Enabled() bool {
	return CurrentState().Enabled
}

// CurrentState derives the mail configuration state from the
// environment.
func CurrentState() State {
	cfg := configFromEnv()
	invalid := cfg.invalidVariables()
	_, killErr := parseBoolEnv("MAIL_KILL_SWITCH")
	state := State{
		Enabled:           len(invalid) == 0,
		KillSwitchInvalid: killErr != nil,
	}
	if !state.Enabled && cfg.mailVariablesSet() {
		state.Partial = true
		state.Invalid = invalid
	}
	return state
}

// configFromEnv reads the raw configuration values.
func configFromEnv() Config {
	return Config{
		Provider:      strings.TrimSpace(os.Getenv("MAIL_PROVIDER")),
		APIKey:        strings.TrimSpace(os.Getenv("MAIL_API_KEY")),
		From:          strings.TrimSpace(os.Getenv("MAIL_FROM")),
		ReplyTo:       strings.TrimSpace(os.Getenv("MAIL_REPLY_TO")),
		WebhookSecret: strings.TrimSpace(os.Getenv("MAIL_WEBHOOK_SECRET")),
		HashKey:       strings.TrimSpace(os.Getenv("MAIL_HASH_KEY")),
		FrontendURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_URL")), "/"),
	}
}

// mailVariablesSet reports whether any mail-specific variable
// carries a value. FRONTEND_URL and the kill switch do not
// count: the first serves other features, the second only
// stops sends.
func (c Config) mailVariablesSet() bool {
	return c.Provider != "" || c.APIKey != "" || c.From != "" ||
		c.ReplyTo != "" || c.WebhookSecret != "" || c.HashKey != ""
}

// FromEnv reads the mail configuration. A missing or invalid
// mandatory value, or an invalid kill switch, is an error,
// never a silent fallback.
func FromEnv() (Config, error) {
	cfg := configFromEnv()
	killSwitch, killErr := parseBoolEnv("MAIL_KILL_SWITCH")
	cfg.KillSwitch = killSwitch
	invalid := cfg.invalidVariables()
	if killErr != nil {
		invalid = append(invalid, "MAIL_KILL_SWITCH")
	}
	if len(invalid) > 0 {
		return cfg, fmt.Errorf("%w: %s", ErrNotConfigured, strings.Join(invalid, ", "))
	}
	return cfg, nil
}

// KillSwitchFromEnv reads only the kill switch, so the switch
// answers generically even when the rest of the configuration
// is absent during an abuse event.
func KillSwitchFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MAIL_KILL_SWITCH"))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// Validate checks the mandatory configuration shape. The kill
// switch is separate and never decides validity.
func (c Config) Validate() error {
	if invalid := c.invalidVariables(); len(invalid) > 0 {
		return fmt.Errorf("%w: %s", ErrNotConfigured, strings.Join(invalid, ", "))
	}
	return nil
}

// invalidVariables names every missing or invalid mandatory
// variable class.
func (c Config) invalidVariables() []string {
	var invalid []string
	if !supportedProvider(c.Provider) {
		invalid = append(invalid, "MAIL_PROVIDER")
	}
	if c.APIKey == "" {
		invalid = append(invalid, "MAIL_API_KEY")
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		invalid = append(invalid, "MAIL_FROM")
	}
	if _, err := mail.ParseAddress(c.ReplyTo); err != nil {
		invalid = append(invalid, "MAIL_REPLY_TO")
	}
	if c.WebhookSecret == "" {
		invalid = append(invalid, "MAIL_WEBHOOK_SECRET")
	}
	if len(c.HashKey) < 16 {
		invalid = append(invalid, "MAIL_HASH_KEY")
	}
	frontend, err := url.Parse(c.FrontendURL)
	if err != nil || (frontend.Scheme != "https" && frontend.Scheme != "http") ||
		frontend.Host == "" || frontend.RawQuery != "" || frontend.Fragment != "" {
		invalid = append(invalid, "FRONTEND_URL")
	}
	return invalid
}

// Message is one authentication mail to send.
type Message struct {
	To             string
	Purpose        Purpose
	Language       string
	Link           string
	IdempotencyKey string
}

// Provider is the generic transactional mail provider. The
// backend outside this package uses only this interface and
// Enabled; provider selection and provider-specific shapes
// stay inside the package.
type Provider interface {
	Send(ctx context.Context, msg Message) error
	VerifyWebhook(headers map[string][]string, body []byte) error
	ParseWebhookEvent(body []byte) (WebhookEvent, error)
}

// NewProvider builds the provider the configuration selects.
func NewProvider(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case providerResend:
		return newResendProvider(cfg), nil
	default:
		return nil, fmt.Errorf("%w: MAIL_PROVIDER", ErrNotConfigured)
	}
}

// supportedProvider reports whether the selector names a
// provider this package implements.
func supportedProvider(name string) bool {
	return name == providerResend
}

// WebhookEvent is the part of a provider event the suppression
// gate reads. Free-text fields stay out, so nothing here can
// carry an address into a log.
type WebhookEvent struct {
	Type       string
	Recipients []string
	BounceType string
}

// NormalizeLanguage maps an app language code or a profile
// language name to a template language. Unknown values fall
// back to English.
func NormalizeLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "en", "english":
		return "en"
	case "it", "italiano", "italian":
		return "it"
	case "es", "español", "espanol", "spanish":
		return "es"
	case "fr", "français", "francais", "french":
		return "fr"
	case "de", "deutsch", "german":
		return "de"
	case "pt", "português", "portugues", "portuguese":
		return "pt"
	case "ru", "русский", "russian":
		return "ru"
	case "zh", "中文", "chinese":
		return "zh"
	case "ja", "日本語", "japanese":
		return "ja"
	case "ko", "한국어", "korean":
		return "ko"
	}
	return "en"
}

type template struct {
	verifySubject string
	verifyBody    string
	resetSubject  string
	resetBody     string
}

// The body holds one %s for the link. Copy is fixed; the expiry
// and the ignore line are part of every template.
var templates = map[string]template{
	"en": {
		verifySubject: "Verify your Vigor account",
		verifyBody:    "Open this link to verify your Vigor account. The link works once and expires in 24 hours.\n\n%s\n\nIf you did not create a Vigor account, ignore this mail. Nothing happens without the link.",
		resetSubject:  "Reset your Vigor password",
		resetBody:     "Open this link to set a new Vigor password. The link works once and expires in 60 minutes.\n\n%s\n\nIf you did not ask for a new password, ignore this mail. Your password stays as it is.",
	},
	"it": {
		verifySubject: "Verifica il tuo account Vigor",
		verifyBody:    "Apri questo link per verificare il tuo account Vigor. Il link funziona una volta e scade tra 24 ore.\n\n%s\n\nSe non hai creato un account Vigor, ignora questa mail. Senza il link non succede nulla.",
		resetSubject:  "Reimposta la password Vigor",
		resetBody:     "Apri questo link per impostare una nuova password Vigor. Il link funziona una volta e scade tra 60 minuti.\n\n%s\n\nSe non hai chiesto una nuova password, ignora questa mail. La tua password resta quella di prima.",
	},
	"es": {
		verifySubject: "Verifica tu cuenta de Vigor",
		verifyBody:    "Abre este enlace para verificar tu cuenta de Vigor. El enlace funciona una vez y caduca en 24 horas.\n\n%s\n\nSi no creaste una cuenta de Vigor, ignora este correo. Sin el enlace no pasa nada.",
		resetSubject:  "Restablece tu contraseña de Vigor",
		resetBody:     "Abre este enlace para crear una nueva contraseña de Vigor. El enlace funciona una vez y caduca en 60 minutos.\n\n%s\n\nSi no pediste una nueva contraseña, ignora este correo. Tu contraseña no cambia.",
	},
	"fr": {
		verifySubject: "Vérifiez votre compte Vigor",
		verifyBody:    "Ouvrez ce lien pour vérifier votre compte Vigor. Le lien fonctionne une fois et expire dans 24 heures.\n\n%s\n\nSi vous n'avez pas créé de compte Vigor, ignorez ce mail. Sans le lien, rien ne se passe.",
		resetSubject:  "Réinitialisez votre mot de passe Vigor",
		resetBody:     "Ouvrez ce lien pour définir un nouveau mot de passe Vigor. Le lien fonctionne une fois et expire dans 60 minutes.\n\n%s\n\nSi vous n'avez pas demandé de nouveau mot de passe, ignorez ce mail. Votre mot de passe ne change pas.",
	},
	"de": {
		verifySubject: "Bestätige dein Vigor-Konto",
		verifyBody:    "Öffne diesen Link, um dein Vigor-Konto zu bestätigen. Der Link funktioniert einmal und läuft in 24 Stunden ab.\n\n%s\n\nWenn du kein Vigor-Konto erstellt hast, ignoriere diese Mail. Ohne den Link passiert nichts.",
		resetSubject:  "Setze dein Vigor-Passwort zurück",
		resetBody:     "Öffne diesen Link, um ein neues Vigor-Passwort zu setzen. Der Link funktioniert einmal und läuft in 60 Minuten ab.\n\n%s\n\nWenn du kein neues Passwort angefordert hast, ignoriere diese Mail. Dein Passwort bleibt unverändert.",
	},
	"pt": {
		verifySubject: "Verifique a sua conta Vigor",
		verifyBody:    "Abra este link para verificar a sua conta Vigor. O link funciona uma vez e expira em 24 horas.\n\n%s\n\nSe não criou uma conta Vigor, ignore este e-mail. Sem o link, nada acontece.",
		resetSubject:  "Redefina a sua senha Vigor",
		resetBody:     "Abra este link para definir uma nova senha Vigor. O link funciona uma vez e expira em 60 minutos.\n\n%s\n\nSe não pediu uma nova senha, ignore este e-mail. A sua senha não muda.",
	},
	"ru": {
		verifySubject: "Подтвердите аккаунт Vigor",
		verifyBody:    "Откройте эту ссылку, чтобы подтвердить аккаунт Vigor. Ссылка работает один раз и истекает через 24 часа.\n\n%s\n\nЕсли вы не создавали аккаунт Vigor, проигнорируйте это письмо. Без ссылки ничего не произойдёт.",
		resetSubject:  "Сброс пароля Vigor",
		resetBody:     "Откройте эту ссылку, чтобы задать новый пароль Vigor. Ссылка работает один раз и истекает через 60 минут.\n\n%s\n\nЕсли вы не запрашивали новый пароль, проигнорируйте это письмо. Ваш пароль не изменится.",
	},
	"zh": {
		verifySubject: "验证你的 Vigor 账户",
		verifyBody:    "打开此链接以验证你的 Vigor 账户。链接只能使用一次，24 小时后失效。\n\n%s\n\n如果你没有创建 Vigor 账户，请忽略这封邮件。没有链接，什么都不会发生。",
		resetSubject:  "重置你的 Vigor 密码",
		resetBody:     "打开此链接以设置新的 Vigor 密码。链接只能使用一次，60 分钟后失效。\n\n%s\n\n如果你没有请求新密码，请忽略这封邮件。你的密码不会改变。",
	},
	"ja": {
		verifySubject: "Vigorアカウントを確認してください",
		verifyBody:    "このリンクを開いてVigorアカウントを確認してください。リンクは1回だけ使え、24時間で期限切れになります。\n\n%s\n\nVigorアカウントを作成していない場合は、このメールを無視してください。リンクなしでは何も起こりません。",
		resetSubject:  "Vigorのパスワードを再設定してください",
		resetBody:     "このリンクを開いて新しいVigorパスワードを設定してください。リンクは1回だけ使え、60分で期限切れになります。\n\n%s\n\n新しいパスワードをリクエストしていない場合は、このメールを無視してください。パスワードは変わりません。",
	},
	"ko": {
		verifySubject: "Vigor 계정을 인증하세요",
		verifyBody:    "이 링크를 열어 Vigor 계정을 인증하세요. 링크는 한 번만 사용할 수 있으며 24시간 후 만료됩니다.\n\n%s\n\nVigor 계정을 만들지 않았다면 이 메일을 무시하세요. 링크 없이는 아무 일도 일어나지 않습니다.",
		resetSubject:  "Vigor 비밀번호를 재설정하세요",
		resetBody:     "이 링크를 열어 새 Vigor 비밀번호를 설정하세요. 링크는 한 번만 사용할 수 있으며 60분 후 만료됩니다.\n\n%s\n\n새 비밀번호를 요청하지 않았다면 이 메일을 무시하세요. 비밀번호는 바뀌지 않습니다.",
	},
}

// Render builds the fixed subject, text, and HTML bodies.
func Render(purpose Purpose, language, link string) (subject, text, htmlBody string) {
	tpl := templates[NormalizeLanguage(language)]
	body := tpl.verifyBody
	subject = tpl.verifySubject
	if purpose == PurposeReset {
		body = tpl.resetBody
		subject = tpl.resetSubject
	}
	text = fmt.Sprintf(body, link)
	escaped := html.EscapeString(link)
	htmlBody = "<p>" + strings.Replace(
		html.EscapeString(fmt.Sprintf(body, "\x00")),
		"\x00",
		`<a href="`+escaped+`">`+escaped+`</a>`,
		1,
	) + "</p>"
	htmlBody = strings.ReplaceAll(htmlBody, "\n\n", "</p><p>")
	return subject, text, htmlBody
}
