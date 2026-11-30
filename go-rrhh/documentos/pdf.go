package documentos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrSinLibreOffice indica que no se encontró LibreOffice para convertir a PDF.
var ErrSinLibreOffice = errors.New("no se encontró LibreOffice (soffice) para convertir el documento a PDF; instálelo o indique la ruta en RRHH_SOFFICE")

// RutaLibreOffice busca el ejecutable de LibreOffice: la ruta configurada, el PATH o la carpeta habitual de Windows.
func RutaLibreOffice(configurada string) string {
	if configurada != "" {
		return configurada
	}
	for _, nombre := range []string{"soffice", "libreoffice"} {
		if ruta, err := exec.LookPath(nombre); err == nil {
			return ruta
		}
	}
	for _, ruta := range []string{`C:\Program Files\LibreOffice\program\soffice.exe`, `C:\Program Files (x86)\LibreOffice\program\soffice.exe`} {
		if _, err := os.Stat(ruta); err == nil {
			return ruta
		}
	}
	return ""
}

// muLibreOffice: un perfil de LibreOffice solo admite una instancia, así que las conversiones van de a una.
var muLibreOffice sync.Mutex

// WordAPDF convierte un .docx a PDF con LibreOffice sin ventana. El perfil de LibreOffice es propio del programa (no el
// del usuario) y se reutiliza: crearlo tarda ~20 s, así que solo la primera conversión paga ese costo.
func WordAPDF(ctx context.Context, soffice string, docx []byte) ([]byte, error) {
	if soffice == "" {
		return nil, ErrSinLibreOffice
	}
	muLibreOffice.Lock()
	defer muLibreOffice.Unlock()

	carpeta, err := os.MkdirTemp("", "rrhh-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(carpeta)
	// En Windows la carpeta temporal llega con el nombre corto (DANIEL~1.OCH) y LibreOffice no abre rutas con "~".
	if larga, err := filepath.EvalSymlinks(carpeta); err == nil {
		carpeta = larga
	}

	entrada := filepath.Join(carpeta, "documento.docx")
	if err := os.WriteFile(entrada, docx, 0o600); err != nil {
		return nil, err
	}
	perfil := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(filepath.Dir(carpeta), "rrhh-libreoffice-perfil"))}
	if !strings.HasPrefix(perfil.Path, "/") {
		perfil.Path = "/" + perfil.Path // Windows: file:///C:/...
	}

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation="+perfil.String(),
		"--headless", "--norestore", "--nolockcheck", "--convert-to", "pdf", "--outdir", carpeta, entrada)
	var salida bytes.Buffer
	cmd.Stdout, cmd.Stderr = &salida, &salida
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("LibreOffice no pudo convertir a PDF: %w (%s)", err, strings.TrimSpace(salida.String()))
	}
	pdf, err := os.ReadFile(filepath.Join(carpeta, "documento.pdf"))
	if err != nil {
		return nil, fmt.Errorf("LibreOffice no generó el PDF (%s): %w", strings.TrimSpace(salida.String()), err)
	}
	return pdf, nil
}
