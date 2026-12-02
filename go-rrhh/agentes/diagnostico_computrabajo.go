package agentes

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go-rrhh/configuracion"
)

// EstadoPerfilComputrabajo resume la salud del directorio de perfil de Chrome de una cuenta.
type EstadoPerfilComputrabajo struct {
	Cuenta                int        `json:"cuenta"`
	Usuario               string     `json:"usuario,omitempty"`
	Directorio            string     `json:"directorio"`
	Existe                bool       `json:"existe"`
	Escribible            bool       `json:"escribible"`
	TieneCookies          bool       `json:"tiene_cookies"`
	CookiesActualizadasEn *time.Time `json:"cookies_actualizadas_en,omitempty"`
	CandadosActivos       []string   `json:"candados_activos,omitempty"`
}

// DiagnosticoEntornoComputrabajo reúne la verificación de paridad entre entorno local y producción.
type DiagnosticoEntornoComputrabajo struct {
	SistemaOperativo       string                     `json:"sistema_operativo"`
	Arquitectura           string                     `json:"arquitectura"`
	Display                string                     `json:"display,omitempty"`
	SinPantallaGrafica     bool                       `json:"sin_pantalla_grafica"`
	ChromeVisible          bool                       `json:"chrome_visible"`
	VentanaFueraDePantalla bool                       `json:"ventana_fuera_de_pantalla"`
	EjecutableChrome       string                     `json:"ejecutable_chrome,omitempty"`
	TesseractDisponible    bool                       `json:"tesseract_disponible"`
	TesseractEspanol       bool                       `json:"tesseract_espanol"`
	ComputrabajoActivo     bool                       `json:"computrabajo_activo"`
	PermiteManual          bool                       `json:"permite_manual"`
	CaptchaAutomatico      bool                       `json:"captcha_automatico"`
	Perfiles               []EstadoPerfilComputrabajo `json:"perfiles"`
	Advertencias           []string                   `json:"advertencias"`
}

// DiagnosticarEntornoComputrabajo inspecciona el entorno actual y reporta inconsistencias que afectan al análisis.
func DiagnosticarEntornoComputrabajo(cfg *configuracion.Configuracion) DiagnosticoEntornoComputrabajo {
	display := strings.TrimSpace(os.Getenv("DISPLAY"))
	sinPantalla := sinPantallaEn(runtime.GOOS, display)
	visible := chromeVisible()
	chromeBin := buscarEjecutableChrome()
	tessOk, tessSpa := detectarTesseract()

	diag := DiagnosticoEntornoComputrabajo{
		SistemaOperativo:       runtime.GOOS,
		Arquitectura:           runtime.GOARCH,
		Display:                display,
		SinPantallaGrafica:     sinPantalla,
		ChromeVisible:          visible,
		VentanaFueraDePantalla: debeOcultarVentanaFueraDePantalla(runtime.GOOS, sinPantalla, visible),
		EjecutableChrome:       chromeBin,
		TesseractDisponible:    tessOk,
		TesseractEspanol:       tessSpa,
		Advertencias:           []string{},
	}

	if cfg != nil {
		diag.ComputrabajoActivo = !cfg.ComputrabajoDesactivado
		diag.PermiteManual = cfg.Ventanas.PermiteManual
		diag.CaptchaAutomatico = cfg.RitmoCT.CaptchaAutomatico
		for i, cuentaCfg := range cfg.CuentasComputrabajo() {
			p := inspeccionarPerfilChrome(i+1, cuentaCfg.UsuarioComputrabajo, cuentaCfg.DirectorioPerfilCP)
			diag.Perfiles = append(diag.Perfiles, p)
			if !p.Existe {
				diag.Advertencias = append(diag.Advertencias, fmt.Sprintf("Cuenta %d (%s): el directorio de perfil %q aún no existe (se creará al primer inicio)", p.Cuenta, p.Usuario, p.Directorio))
			} else if !p.Escribible {
				diag.Advertencias = append(diag.Advertencias, fmt.Sprintf("Cuenta %d (%s): el directorio de perfil %q no tiene permisos de escritura", p.Cuenta, p.Usuario, p.Directorio))
			}
			if p.Existe && !p.TieneCookies {
				diag.Advertencias = append(diag.Advertencias, fmt.Sprintf("Cuenta %d (%s): el perfil no tiene cookies de sesión guardadas; es probable que el portal solicite inicio de sesión y verificación", p.Cuenta, p.Usuario))
			}
			if len(p.CandadosActivos) > 0 {
				diag.Advertencias = append(diag.Advertencias, fmt.Sprintf("Cuenta %d (%s): hay candados de perfil activos (%s); verifique si quedó un Chrome huérfano", p.Cuenta, p.Usuario, strings.Join(p.CandadosActivos, ", ")))
			}
		}
	}

	if sinPantalla {
		diag.Advertencias = append(diag.Advertencias, "Linux sin variable DISPLAY: Chrome correrá en modo headless y Computrabajo suele responder HTTP 403; ejecute con xvfb-run --auto-servernum --server-args=\"-screen 0 1366x860x24\"")
	}
	if chromeBin == "" {
		diag.Advertencias = append(diag.Advertencias, "No se encontró un binario de Google Chrome o Chromium en las rutas estándar ni en PATH")
	}
	if !tessOk {
		diag.Advertencias = append(diag.Advertencias, "Tesseract OCR no está instalado: las hojas de vida escaneadas en imagen no podrán extraer texto")
	} else if !tessSpa {
		diag.Advertencias = append(diag.Advertencias, "Falta el paquete de idioma español de Tesseract (spa): instale tesseract-ocr-spa para mejorar la lectura de hojas de vida")
	}
	if diag.CaptchaAutomatico {
		diag.Advertencias = append(diag.Advertencias, "RRHH_CT_CAPTCHA_AUTO está activo: se recomienda desactivarlo y usar verificación asistida en sesión visible para no agravar bloqueos")
	}

	return diag
}

func inspeccionarPerfilChrome(cuenta int, usuario, dirPerfil string) EstadoPerfilComputrabajo {
	estado := EstadoPerfilComputrabajo{
		Cuenta:     cuenta,
		Usuario:    usuario,
		Directorio: dirPerfil,
	}
	info, err := os.Stat(dirPerfil)
	if err != nil || !info.IsDir() {
		return estado
	}
	estado.Existe = true

	// Comprobar escritura creando y eliminando un archivo temporal de prueba.
	if f, err := os.CreateTemp(dirPerfil, ".permiso-*"); err == nil {
		nombre := f.Name()
		_ = f.Close()
		_ = os.Remove(nombre)
		estado.Escribible = true
	}

	for _, rel := range []string{
		filepath.Join("Default", "Network", "Cookies"),
		filepath.Join("Default", "Cookies"),
	} {
		if st, err := os.Stat(filepath.Join(dirPerfil, rel)); err == nil && st.Size() > 0 {
			estado.TieneCookies = true
			t := st.ModTime().UTC()
			estado.CookiesActualizadasEn = &t
			break
		}
	}

	for _, candado := range []string{"lockfile", "SingletonLock", "SingletonCookie", "SingletonSocket"} {
		if _, err := os.Lstat(filepath.Join(dirPerfil, candado)); err == nil {
			estado.CandadosActivos = append(estado.CandadosActivos, candado)
		}
	}
	return estado
}

func buscarEjecutableChrome() string {
	candidatos := []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"}
	if runtime.GOOS == "windows" {
		candidatos = append(candidatos,
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
		)
	}
	for _, c := range candidatos {
		if strings.TrimSpace(c) == "" {
			continue
		}
		if filepath.IsAbs(c) {
			if _, err := os.Stat(c); err == nil {
				return c
			}
			continue
		}
		if ruta, err := exec.LookPath(c); err == nil {
			return ruta
		}
	}
	return ""
}

func detectarTesseract() (disponible, espanol bool) {
	ruta, err := exec.LookPath("tesseract")
	if err != nil || ruta == "" {
		return false, false
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelar()
	out, err := exec.CommandContext(ctx, ruta, "--list-langs").CombinedOutput()
	if err != nil {
		return true, false
	}
	for _, linea := range strings.Split(string(out), "\n") {
		if strings.EqualFold(strings.TrimSpace(linea), "spa") {
			return true, true
		}
	}
	return true, false
}
