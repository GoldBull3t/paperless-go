package api

import (
	"net/http"
	"strings"
)

// PortalStrings holds localized UI copy for all custom Go-rendered HTML portals.
type PortalStrings struct {
	HTMLLang        string
	NavLabel        string
	ToggleTheme     string
	BackToDashboard string
	NavVault        string
	NavScanner      string
	PageNotFound    string
	PageNotFoundMsg string
	ReturnHome      string
	ShareExpired    string
	ShareExpiredMsg string
	ShareCopyLink   string
	ShareFullscreen string
	ShareDownload   string
	ShareNoPreview  string
	ShareCopied     string
	ShareCopyFail   string
	ShareNoExp      string
	ShareExpiresOn  string

	// Login & 2FA
	SignInTitle       string
	LoginSubtitle     string
	Username          string
	Password          string
	TogglePassword    string
	CapsLockWarning   string
	RememberMe        string
	SignInButton      string
	Verifying         string
	OrContinueWithPwd string
	SignInWithSSO     string
	ProtectedDMS      string
	TwoFATitle        string
	TwoFADesc         string
	TwoFACodeLabel    string
	TwoFAVerifyBtn    string
	BackToSignIn      string

	// Vault
	VaultTitle           string
	VaultBadge           string
	VaultChecking        string
	VaultSubDesc         string
	VaultLoading         string
	VaultUnconfigured    string
	VaultLocked          string
	VaultUnlocked        string
	VaultSetupHeading    string
	VaultSetupDesc       string
	VaultMasterPass      string
	VaultConfirmPass     string
	VaultPassPlaceholder string
	VaultAutoLock        string
	VaultAutoLock15      string
	VaultAutoLock30      string
	VaultAutoLock60      string
	VaultAutoLock240     string
	VaultAutoLockOff     string
	VaultSetupBtn        string
	VaultUnlockHeading   string
	VaultUnlockDesc      string
	VaultUnlockBtn       string
	VaultForgotPass      string
	VaultActiveHeading   string
	VaultLockNow         string
	VaultAutoLockIn      string
	VaultSecControls     string
	VaultChangePass      string
	VaultChangePassDesc  string
	VaultRotateKey       string
	VaultRotateKeyDesc   string
	VaultCurrentPass     string
	VaultNewPass         string
	VaultSavePass        string
	VaultCancel          string
	VaultConfirmRotate   string
	VaultRecoveryHeading string
	VaultRecoveryDesc    string
	VaultRecoveryKey     string
	VaultRecoverBtn      string
	VaultRecCreatedTitle string
	VaultRecCreatedDesc  string
	VaultRecConfirmCheck string
	VaultCopyKey         string
	VaultDownloadKit     string
	VaultContinue        string
	VaultDocsProtected   string
	VaultStrengthLabel   string
	VaultStrengthWeak    string
	VaultStrengthFair    string
	VaultStrengthStrong  string
	VaultPassMismatch    string
	VaultCopiedToast     string
	VaultCopyFailToast   string
	VaultKitDownloaded   string
	VaultLockedToast     string
	VaultUnlockedToast   string
	VaultPassUpdated     string
	VaultKeyRotated      string
	VaultErrorGeneric    string

	// Scanner
	ScannerTitle       string
	ScannerBadge       string
	ScannerHeading     string
	ScannerDesc        string
	ScannerAddBtn      string
	ScannerRegHeading  string
	ScannerRegDesc     string
	ScannerNameLabel   string
	ScannerURLLabel    string
	ScannerTestBtn     string
	ScannerSaveBtn     string
	ScannerSelectLabel string
	ScannerPresets     string
	ScannerPresetDoc   string
	ScannerPresetInv   string
	ScannerPresetPhoto string
	ScannerPresetDup   string
	ScannerResLabel    string
	ScannerColorLabel  string
	ScannerSourceLabel string
	ScannerDuplexLabel string
	ScannerDocName     string
	ScannerStartBtn    string
	ScannerStarting    string
	ScannerNoFound     string
	ScannerClose       string
	ScannerStatusIdle  string
	ScannerJobQueued   string
	ScannerJobDone     string
	ScannerJobFailed   string
	ScannerOpenDoc     string
}

func resolvePortalLang(r *http.Request) string {
	if r == nil {
		return "en-US"
	}
	path := r.URL.Path
	if len(path) >= 6 && path[0] == '/' && path[3] == '-' {
		prefix := path[1:6]
		if prefix == "pt-PT" || prefix == "pt-BR" || prefix == "en-US" {
			return prefix
		}
	}
	if c, err := r.Cookie("django_language"); err == nil {
		switch c.Value {
		case "pt-PT", "pt-BR", "en-US":
			return c.Value
		}
	}
	accept := strings.ToLower(r.Header.Get("Accept-Language"))
	if strings.Contains(accept, "pt-br") {
		return "pt-BR"
	}
	if strings.Contains(accept, "pt") {
		return "pt-PT"
	}
	return "en-US"
}

func getPortalStrings(r *http.Request) PortalStrings {
	switch resolvePortalLang(r) {
	case "pt-PT":
		return PortalStrings{
			HTMLLang:             "pt-PT",
			NavLabel:             "Navegação do portal",
			ToggleTheme:          "Alternar tema claro/escuro",
			BackToDashboard:      "← Painel",
			NavVault:             "Cofre",
			NavScanner:           "Scanner",
			PageNotFound:         "Página não encontrada",
			PageNotFoundMsg:      "A página ou recurso solicitado não foi encontrado nesta instância do Paperless.",
			ReturnHome:           "← Voltar ao Painel",
			ShareExpired:         "Link de partilha expirado",
			ShareExpiredMsg:      "Este link de partilha expirou e já não está acessível. Peça um novo link ao proprietário.",
			ShareCopyLink:        "Copiar link",
			ShareFullscreen:      "Ecrã inteiro",
			ShareDownload:        "Descarregar",
			ShareNoPreview:       "A pré-visualização direta não está disponível para este tipo de ficheiro.",
			ShareCopied:          "Link copiado para a área de transferência!",
			ShareCopyFail:        "Não foi possível copiar o link automaticamente.",
			ShareNoExp:           "Sem validade",
			ShareExpiresOn:       "Expira em",
			SignInTitle:          "Iniciar sessão - Paperless-ngx",
			LoginSubtitle:        "Gestão Documental Rápida em Go",
			Username:             "Utilizador",
			Password:             "Palavra-passe",
			TogglePassword:       "Mostrar ou ocultar palavra-passe",
			CapsLockWarning:      "Atenção: Caps Lock está ATIVO",
			RememberMe:           "Manter sessão iniciada neste navegador",
			SignInButton:         "Iniciar sessão",
			Verifying:            "A verificar...",
			OrContinueWithPwd:    "ou continuar com palavra-passe",
			SignInWithSSO:        "Iniciar sessão com",
			ProtectedDMS:         "Gestão Documental Protegida",
			TwoFATitle:           "Autenticação de dois fatores",
			TwoFADesc:            "Introduza o código de 6 dígitos da app autenticadora ou um código de recuperação para",
			TwoFACodeLabel:       "Código de Autenticação / Recuperação",
			TwoFAVerifyBtn:       "Verificar e Entrar",
			BackToSignIn:         "← Voltar ao início de sessão",
			VaultTitle:           "Cofre Criptográfico - Paperless-ngx",
			VaultBadge:           "Cofre de Segurança",
			VaultChecking:        "A verificar estado do cofre...",
			VaultSubDesc:         "Cifragem em envelope AES-256-GCM e Argon2id",
			VaultLoading:         "A carregar...",
			VaultUnconfigured:    "Cofre não configurado",
			VaultLocked:          "Bloqueado",
			VaultUnlocked:        "Desbloqueado",
			VaultSetupHeading:    "Configurar Cofre Criptográfico",
			VaultSetupDesc:       "Defina uma palavra-passe mestra para ativar a cifragem autenticada de documentos sensíveis.",
			VaultMasterPass:      "Palavra-passe mestra",
			VaultConfirmPass:     "Confirmar palavra-passe mestra",
			VaultPassPlaceholder: "Mínimo 8 caracteres",
			VaultAutoLock:        "Bloqueio automático",
			VaultAutoLock15:      "15 minutos",
			VaultAutoLock30:      "30 minutos (Recomendado)",
			VaultAutoLock60:      "1 hora",
			VaultAutoLock240:     "4 horas",
			VaultAutoLockOff:     "Desativado (apenas manual)",
			VaultSetupBtn:        "Inicializar e Gerar Chave de Recuperação",
			VaultUnlockHeading:   "Desbloquear Cofre",
			VaultUnlockDesc:      "Introduza a palavra-passe mestra para decifrar a chave em memória.",
			VaultUnlockBtn:       "Desbloquear Cofre",
			VaultForgotPass:      "Esqueceu a palavra-passe? Usar Chave de Recuperação →",
			VaultActiveHeading:   "Cofre Ativo e Desbloqueado",
			VaultLockNow:         "Bloquear Agora",
			VaultAutoLockIn:      "Bloqueio automático em:",
			VaultSecControls:     "Controlos de Segurança do Cofre",
			VaultChangePass:      "Alterar Palavra-passe Mestra",
			VaultChangePassDesc:  "Recifra a chave mestra com novo salt Argon2id sem reescrever ficheiros.",
			VaultRotateKey:       "Rodar Chave de Cifragem (VMEK)",
			VaultRotateKeyDesc:   "Gera nova chave de 256 bits e recifra atomicamente todos os documentos do cofre.",
			VaultCurrentPass:     "Palavra-passe mestra atual",
			VaultNewPass:         "Nova palavra-passe mestra (mín. 8 caract.)",
			VaultSavePass:        "Guardar Palavra-passe",
			VaultCancel:          "Cancelar",
			VaultConfirmRotate:   "Confirmar e Rodar Chave",
			VaultRecoveryHeading: "Recuperação de Emergência do Cofre",
			VaultRecoveryDesc:    "Cole a sua Chave de Recuperação de 32 caracteres para redefinir a palavra-passe mestra.",
			VaultRecoveryKey:     "Chave de Recuperação",
			VaultRecoverBtn:      "Recuperar Cofre e Redefinir",
			VaultRecCreatedTitle: "Chave de Recuperação Criada!",
			VaultRecCreatedDesc:  "Guarde esta chave num local seguro (gestor de palavras-passe ou cofre). É a única forma de recuperar os documentos se perder a palavra-passe mestra.",
			VaultRecConfirmCheck: "Copiei ou descarreguei esta Chave de Recuperação em segurança.",
			VaultCopyKey:         "Copiar Chave",
			VaultDownloadKit:     "Descarregar Kit (.txt)",
			VaultContinue:        "Continuar",
			VaultDocsProtected:   "documentos protegidos por cifragem",
			VaultStrengthLabel:   "Força:",
			VaultStrengthWeak:    "Fraca",
			VaultStrengthFair:    "Razoável",
			VaultStrengthStrong:  "Forte",
			VaultPassMismatch:    "As palavras-passe não coincidem.",
			VaultCopiedToast:     "Chave copiada para a área de transferência!",
			VaultCopyFailToast:   "Não foi possível copiar automaticamente.",
			VaultKitDownloaded:   "Kit de recuperação descarregado.",
			VaultLockedToast:     "Cofre bloqueado.",
			VaultUnlockedToast:   "Cofre desbloqueado com sucesso.",
			VaultPassUpdated:     "Palavra-passe mestra alterada.",
			VaultKeyRotated:      "Chave VMEK rodada! Guarde a nova chave de recuperação.",
			VaultErrorGeneric:    "Ocorreu um erro. Tente novamente.",
			ScannerTitle:         "Digitalizador de Rede - Paperless-ngx",
			ScannerBadge:         "Portal Scanner",
			ScannerHeading:       "Digitalizador de Rede eSCL",
			ScannerDesc:          "Digitalize diretamente a partir de multifuncionais de rede compatíveis com eSCL 2.0.",
			ScannerAddBtn:        "+ Registar Scanner",
			ScannerRegHeading:    "Registar Digitalizador de Rede",
			ScannerRegDesc:       "Indique o IP ou hostname de uma impressora/scanner compatível com eSCL / PWG.",
			ScannerNameLabel:     "Nome do Scanner (opcional)",
			ScannerURLLabel:      "URL / IP do Scanner (ex.: 192.168.1.50)",
			ScannerTestBtn:       "Testar Ligação",
			ScannerSaveBtn:       "Guardar Scanner",
			ScannerSelectLabel:   "Scanner Selecionado",
			ScannerPresets:       "Predefinições rápidas",
			ScannerPresetDoc:     "Documento P&B (300 dpi)",
			ScannerPresetInv:     "Fatura Cor (300 dpi)",
			ScannerPresetPhoto:   "Foto Alta (600 dpi)",
			ScannerPresetDup:     "Frente & Verso (ADF)",
			ScannerResLabel:      "Resolução (DPI)",
			ScannerColorLabel:    "Modo de Cor",
			ScannerSourceLabel:   "Origem",
			ScannerDuplexLabel:   "Digitalização frente e verso (Duplex ADF)",
			ScannerDocName:       "Nome do Documento",
			ScannerStartBtn:      "Iniciar Digitalização",
			ScannerStarting:      "A iniciar digitalização...",
			ScannerNoFound:       "Nenhum scanner registado. Adicione um acima.",
			ScannerClose:         "Fechar",
			ScannerStatusIdle:    "Pronto",
			ScannerJobQueued:     "Digitalização em fila...",
			ScannerJobDone:       "Documento digitalizado com sucesso!",
			ScannerJobFailed:     "Falha na digitalização.",
			ScannerOpenDoc:       "Abrir documento →",
		}
	case "pt-BR":
		return PortalStrings{
			HTMLLang:             "pt-BR",
			NavLabel:             "Navegação do portal",
			ToggleTheme:          "Alternar tema claro/escuro",
			BackToDashboard:      "← Painel",
			NavVault:             "Cofre",
			NavScanner:           "Scanner",
			PageNotFound:         "Página não encontrada",
			PageNotFoundMsg:      "A página ou recurso solicitado não foi encontrado nesta instância do Paperless.",
			ReturnHome:           "← Voltar ao Painel",
			ShareExpired:         "Link de compartilhamento expirado",
			ShareExpiredMsg:      "Este link expirou e não está mais acessível. Solicite um novo link ao proprietário.",
			ShareCopyLink:        "Copiar link",
			ShareFullscreen:      "Tela cheia",
			ShareDownload:        "Baixar",
			ShareNoPreview:       "A pré-visualização direta não está disponível para este tipo de arquivo.",
			ShareCopied:          "Link copiado para a área de transferência!",
			ShareCopyFail:        "Não foi possível copiar o link automaticamente.",
			ShareNoExp:           "Sem expiração",
			ShareExpiresOn:       "Expira em",
			SignInTitle:          "Entrar - Paperless-ngx",
			LoginSubtitle:        "Gestão Documental Rápida em Go",
			Username:             "Usuário",
			Password:             "Senha",
			TogglePassword:       "Mostrar ou ocultar senha",
			CapsLockWarning:      "Atenção: Caps Lock está ATIVADO",
			RememberMe:           "Manter conectado neste navegador",
			SignInButton:         "Entrar",
			Verifying:            "Verificando...",
			OrContinueWithPwd:    "ou continue com senha",
			SignInWithSSO:        "Entrar com",
			ProtectedDMS:         "Gestão Documental Protegida",
			TwoFATitle:           "Autenticação em dois fatores",
			TwoFADesc:            "Digite o código de 6 dígitos do aplicativo autenticador ou um código de recuperação para",
			TwoFACodeLabel:       "Código de Autenticação / Recuperação",
			TwoFAVerifyBtn:       "Verificar e Entrar",
			BackToSignIn:         "← Voltar ao login",
			VaultTitle:           "Cofre Criptográfico - Paperless-ngx",
			VaultBadge:           "Cofre de Segurança",
			VaultChecking:        "Verificando status do cofre...",
			VaultSubDesc:         "Criptografia em envelope AES-256-GCM e Argon2id",
			VaultLoading:         "Carregando...",
			VaultUnconfigured:    "Cofre não configurado",
			VaultLocked:          "Bloqueado",
			VaultUnlocked:        "Desbloqueado",
			VaultSetupHeading:    "Configurar Cofre Criptográfico",
			VaultSetupDesc:       "Defina uma senha mestra para ativar a criptografia autenticada de documentos sensíveis.",
			VaultMasterPass:      "Senha mestra",
			VaultConfirmPass:     "Confirmar senha mestra",
			VaultPassPlaceholder: "Mínimo 8 caracteres",
			VaultAutoLock:        "Bloqueio automático",
			VaultAutoLock15:      "15 minutos",
			VaultAutoLock30:      "30 minutos (Recomendado)",
			VaultAutoLock60:      "1 hora",
			VaultAutoLock240:     "4 horas",
			VaultAutoLockOff:     "Desativado (somente manual)",
			VaultSetupBtn:        "Inicializar e Gerar Chave de Recuperação",
			VaultUnlockHeading:   "Desbloquear Cofre",
			VaultUnlockDesc:      "Digite a senha mestra para descriptografar a chave em memória.",
			VaultUnlockBtn:       "Desbloquear Cofre",
			VaultForgotPass:      "Esqueceu a senha? Usar Chave de Recuperação →",
			VaultActiveHeading:   "Cofre Ativo e Desbloqueado",
			VaultLockNow:         "Bloquear Agora",
			VaultAutoLockIn:      "Bloqueio automático em:",
			VaultSecControls:     "Controles de Segurança do Cofre",
			VaultChangePass:      "Alterar Senha Mestra",
			VaultChangePassDesc:  "Recriptografa a chave mestra com novo salt Argon2id sem reescrever arquivos.",
			VaultRotateKey:       "Rotacionar Chave (VMEK)",
			VaultRotateKeyDesc:   "Gera nova chave de 256 bits e recriptografa atomicamente todos os documentos.",
			VaultCurrentPass:     "Senha mestra atual",
			VaultNewPass:         "Nova senha mestra (mín. 8 caract.)",
			VaultSavePass:        "Salvar Senha",
			VaultCancel:          "Cancelar",
			VaultConfirmRotate:   "Confirmar e Rotacionar",
			VaultRecoveryHeading: "Recuperação de Emergência do Cofre",
			VaultRecoveryDesc:    "Cole sua Chave de Recuperação de 32 caracteres para redefinir a senha mestra.",
			VaultRecoveryKey:     "Chave de Recuperação",
			VaultRecoverBtn:      "Recuperar Cofre e Redefinir",
			VaultRecCreatedTitle: "Chave de Recuperação Criada!",
			VaultRecCreatedDesc:  "Guarde esta chave em local seguro. Ela é a única forma de recuperar os documentos se perder a senha mestra.",
			VaultRecConfirmCheck: "Copiei ou baixei esta Chave de Recuperação em segurança.",
			VaultCopyKey:         "Copiar Chave",
			VaultDownloadKit:     "Baixar Kit (.txt)",
			VaultContinue:        "Continuar",
			VaultDocsProtected:   "documentos protegidos por criptografia",
			VaultStrengthLabel:   "Força:",
			VaultStrengthWeak:    "Fraca",
			VaultStrengthFair:    "Média",
			VaultStrengthStrong:  "Forte",
			VaultPassMismatch:    "As senhas não coincidem.",
			VaultCopiedToast:     "Chave copiada para a área de transferência!",
			VaultCopyFailToast:   "Não foi possível copiar automaticamente.",
			VaultKitDownloaded:   "Kit de recuperação baixado.",
			VaultLockedToast:     "Cofre bloqueado.",
			VaultUnlockedToast:   "Cofre desbloqueado com sucesso.",
			VaultPassUpdated:     "Senha mestra alterada.",
			VaultKeyRotated:      "Chave VMEK rotacionada! Salve a nova chave de recuperação.",
			VaultErrorGeneric:    "Ocorreu um erro. Tente novamente.",
			ScannerTitle:         "Scanner de Rede - Paperless-ngx",
			ScannerBadge:         "Portal Scanner",
			ScannerHeading:       "Scanner de Rede eSCL",
			ScannerDesc:          "Digitalize diretamente de multifuncionais de rede compatíveis com eSCL 2.0.",
			ScannerAddBtn:        "+ Cadastrar Scanner",
			ScannerRegHeading:    "Cadastrar Scanner de Rede",
			ScannerRegDesc:       "Informe o IP ou hostname de uma impressora/scanner compatível com eSCL / PWG.",
			ScannerNameLabel:     "Nome do Scanner (opcional)",
			ScannerURLLabel:      "URL / IP do Scanner (ex.: 192.168.1.50)",
			ScannerTestBtn:       "Testar Conexão",
			ScannerSaveBtn:       "Salvar Scanner",
			ScannerSelectLabel:   "Scanner Selecionado",
			ScannerPresets:       "Predefinições rápidas",
			ScannerPresetDoc:     "Documento P&B (300 dpi)",
			ScannerPresetInv:     "Nota Fiscal Cor (300 dpi)",
			ScannerPresetPhoto:   "Foto Alta (600 dpi)",
			ScannerPresetDup:     "Frente e Verso (ADF)",
			ScannerResLabel:      "Resolução (DPI)",
			ScannerColorLabel:    "Modo de Cor",
			ScannerSourceLabel:   "Origem",
			ScannerDuplexLabel:   "Digitalização frente e verso (Duplex ADF)",
			ScannerDocName:       "Nome do Documento",
			ScannerStartBtn:      "Iniciar Digitalização",
			ScannerStarting:      "Iniciando digitalização...",
			ScannerNoFound:       "Nenhum scanner cadastrado. Adicione um acima.",
			ScannerClose:         "Fechar",
			ScannerStatusIdle:    "Pronto",
			ScannerJobQueued:     "Digitalização na fila...",
			ScannerJobDone:       "Documento digitalizado com sucesso!",
			ScannerJobFailed:     "Falha na digitalização.",
			ScannerOpenDoc:       "Abrir documento →",
		}
	default:
		return PortalStrings{
			HTMLLang:             "en",
			NavLabel:             "Portal navigation",
			ToggleTheme:          "Toggle light/dark theme",
			BackToDashboard:      "← Dashboard",
			NavVault:             "Vault",
			NavScanner:           "Scanner",
			PageNotFound:         "Page Not Found",
			PageNotFoundMsg:      "The page or resource you requested could not be found on this Paperless instance.",
			ReturnHome:           "← Return to Dashboard",
			ShareExpired:         "Share Link Expired",
			ShareExpiredMsg:      "This document share link has expired and is no longer accessible. Please contact the owner for a new link.",
			ShareCopyLink:        "Copy Link",
			ShareFullscreen:      "Fullscreen",
			ShareDownload:        "Download",
			ShareNoPreview:       "Direct preview is not available for this file type.",
			ShareCopied:          "Link copied to clipboard!",
			ShareCopyFail:        "Could not copy link automatically.",
			ShareNoExp:           "No expiration",
			ShareExpiresOn:       "Expires",
			SignInTitle:          "Sign in - Paperless-ngx",
			LoginSubtitle:        "High-Performance Go Backend",
			Username:             "Username",
			Password:             "Password",
			TogglePassword:       "Toggle password visibility",
			CapsLockWarning:      "Warning: Caps Lock is ON",
			RememberMe:           "Remember me on this browser",
			SignInButton:         "Sign in",
			Verifying:            "Verifying...",
			OrContinueWithPwd:    "or continue with password",
			SignInWithSSO:        "Sign in with",
			ProtectedDMS:         "Protected Document Management",
			TwoFATitle:           "Two-Factor Authentication",
			TwoFADesc:            "Enter your 6-digit authenticator code or recovery code for",
			TwoFACodeLabel:       "Authentication / Recovery Code",
			TwoFAVerifyBtn:       "Verify & Sign in",
			BackToSignIn:         "← Back to sign in",
			VaultTitle:           "Cryptographic Vault - Paperless-ngx",
			VaultBadge:           "Security Vault",
			VaultChecking:        "Checking Vault Status...",
			VaultSubDesc:         "Envelope Encryption with AES-256-GCM & Argon2id",
			VaultLoading:         "Loading...",
			VaultUnconfigured:    "Not Configured",
			VaultLocked:          "Locked",
			VaultUnlocked:        "Unlocked",
			VaultSetupHeading:    "Configure Cryptographic Vault",
			VaultSetupDesc:       "Set a master passphrase to enable authenticated envelope encryption for sensitive documents.",
			VaultMasterPass:      "Master Password",
			VaultConfirmPass:     "Confirm Master Password",
			VaultPassPlaceholder: "At least 8 characters",
			VaultAutoLock:        "Automatic Lock Timeout",
			VaultAutoLock15:      "15 Minutes",
			VaultAutoLock30:      "30 Minutes (Recommended)",
			VaultAutoLock60:      "1 Hour",
			VaultAutoLock240:     "4 Hours",
			VaultAutoLockOff:     "Disabled (Lock manually only)",
			VaultSetupBtn:        "Initialize & Generate Recovery Key",
			VaultUnlockHeading:   "Unlock Cryptographic Vault",
			VaultUnlockDesc:      "Enter your master password to decrypt the Master Encryption Key in memory.",
			VaultUnlockBtn:       "Unlock Vault",
			VaultForgotPass:      "Forgot Master Password? Use Emergency Recovery Key →",
			VaultActiveHeading:   "Vault Active & Unlocked",
			VaultLockNow:         "Lock Immediately",
			VaultAutoLockIn:      "Auto-lock in:",
			VaultSecControls:     "Vault Security Controls",
			VaultChangePass:      "Change Master Password",
			VaultChangePassDesc:  "Re-wraps Master Key with new Argon2id salt without rewriting files.",
			VaultRotateKey:       "Rotate Encryption Key (VMEK)",
			VaultRotateKeyDesc:   "Generates a fresh 256-bit VMEK and atomically re-encrypts all vault documents.",
			VaultCurrentPass:     "Current Master Password",
			VaultNewPass:         "New Master Password (min 8 chars)",
			VaultSavePass:        "Save Password",
			VaultCancel:          "Cancel",
			VaultConfirmRotate:   "Confirm & Rotate Key",
			VaultRecoveryHeading: "Emergency Vault Recovery",
			VaultRecoveryDesc:    "Paste your 32-character Emergency Recovery Key to reset your master password.",
			VaultRecoveryKey:     "Recovery Key",
			VaultRecoverBtn:      "Recover Vault & Reset Password",
			VaultRecCreatedTitle: "Emergency Recovery Key Created!",
			VaultRecCreatedDesc:  "Copy and store this key securely. If you lose your master password, it is the only way to recover your encrypted documents.",
			VaultRecConfirmCheck: "I have safely copied or downloaded this Emergency Recovery Key.",
			VaultCopyKey:         "Copy Key",
			VaultDownloadKit:     "Download Kit (.txt)",
			VaultContinue:        "Continue",
			VaultDocsProtected:   "documents under encrypted protection",
			VaultStrengthLabel:   "Strength:",
			VaultStrengthWeak:    "Weak",
			VaultStrengthFair:    "Fair",
			VaultStrengthStrong:  "Strong",
			VaultPassMismatch:    "Passwords do not match.",
			VaultCopiedToast:     "Recovery key copied to clipboard!",
			VaultCopyFailToast:   "Could not copy key automatically.",
			VaultKitDownloaded:   "Recovery kit downloaded.",
			VaultLockedToast:     "Vault locked.",
			VaultUnlockedToast:   "Vault unlocked successfully.",
			VaultPassUpdated:     "Master password changed.",
			VaultKeyRotated:      "VMEK rotated! Save your new recovery key securely.",
			VaultErrorGeneric:    "An error occurred. Please try again.",
			ScannerTitle:         "Network Scanner - Paperless-ngx",
			ScannerBadge:         "Scanner Portal",
			ScannerHeading:       "eSCL Driverless Network Scanner",
			ScannerDesc:          "Directly scan from network multifunction printers using open eSCL 2.0 protocol.",
			ScannerAddBtn:        "+ Register Scanner",
			ScannerRegHeading:    "Register Network Scanner",
			ScannerRegDesc:       "Enter the IP or hostname of an eSCL / PWG compatible network scanner or printer.",
			ScannerNameLabel:     "Scanner Name (Optional)",
			ScannerURLLabel:      "Scanner URL / IP (e.g. 192.168.1.50)",
			ScannerTestBtn:       "Test Connection",
			ScannerSaveBtn:       "Save Scanner",
			ScannerSelectLabel:   "Selected Scanner",
			ScannerPresets:       "Quick presets",
			ScannerPresetDoc:     "Document B&W (300 dpi)",
			ScannerPresetInv:     "Invoice Color (300 dpi)",
			ScannerPresetPhoto:   "Photo High (600 dpi)",
			ScannerPresetDup:     "Duplex (ADF)",
			ScannerResLabel:      "Resolution (DPI)",
			ScannerColorLabel:    "Color Mode",
			ScannerSourceLabel:   "Source",
			ScannerDuplexLabel:   "Two-sided scanning (Duplex ADF)",
			ScannerDocName:       "Document Name",
			ScannerStartBtn:      "Start Scan",
			ScannerStarting:      "Starting scan...",
			ScannerNoFound:       "No scanners registered yet. Add one above.",
			ScannerClose:         "Close",
			ScannerStatusIdle:    "Ready",
			ScannerJobQueued:     "Scan job queued...",
			ScannerJobDone:       "Document scanned successfully!",
			ScannerJobFailed:     "Scan job failed.",
			ScannerOpenDoc:       "Open document →",
		}
	}
}
