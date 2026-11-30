package servidor

import (
	"context"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// plazoCompresion es lo máximo que se espera a Ghostscript; si se pasa, se sube el PDF original.
const plazoCompresion = 90 * time.Second

// cupoCompresion limita cuántos PDF se comprimen a la vez: Ghostscript gasta un núcleo entero por archivo.
var cupoCompresion = make(chan struct{}, max(1, runtime.NumCPU()/2))

var ghostscript = sync.OnceValue(func() string {
	for _, nombre := range []string{"gs", "gswin64c", "gswin32c"} {
		if ruta, err := exec.LookPath(nombre); err == nil {
			return ruta
		}
	}
	log.Printf("[!] Ghostscript no está instalado: los PDF se guardan sin comprimir (instala gs para reducir su peso)")
	return ""
})

// comprimirPDF reemplaza el archivo por una versión más liviana con Ghostscript (imágenes a 150 ppp, calidad JPEG
// media: una cédula escaneada o una foto se lee igual y pesa una fracción). Devuelve el tamaño final.
// Es de mejor esfuerzo: si no hay Ghostscript, falla, tarda de más o el resultado no baja de ~90 %, queda el original.
func comprimirPDF(ctx context.Context, ruta string, bytes int64) int64 {
	gs := ghostscript()
	if gs == "" {
		return bytes
	}
	select {
	case cupoCompresion <- struct{}{}:
		defer func() { <-cupoCompresion }()
	case <-ctx.Done():
		return bytes
	}
	ctx, cancel := context.WithTimeout(ctx, plazoCompresion)
	defer cancel()

	salida := ruta + ".min"
	defer os.Remove(salida)
	cmd := exec.CommandContext(ctx, gs, "-sDEVICE=pdfwrite", "-dCompatibilityLevel=1.5", "-dPDFSETTINGS=/ebook",
		"-dDetectDuplicateImages=true", "-dNOPAUSE", "-dBATCH", "-dQUIET", "-dSAFER", "-sOutputFile="+salida, ruta)
	if err := cmd.Run(); err != nil {
		log.Printf("[!] No se pudo comprimir el PDF, se sube el original: %v", err)
		return bytes
	}
	info, err := os.Stat(salida)
	if err != nil || info.Size() == 0 || info.Size() >= bytes*9/10 {
		return bytes
	}
	if err := os.Rename(salida, ruta); err != nil {
		return bytes
	}
	return info.Size()
}
