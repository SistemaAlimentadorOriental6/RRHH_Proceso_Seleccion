package servidor

import (
	"context"
	"io"
	"log"
	"net/http"

	"go-rrhh/agentes"
)

const maxCargaHojasVida = 60 << 20 // 60 MB por envío (hasta 15 MB por archivo, ver agentes)

// ManejarCargarHojasVida sirve POST /api/hojas-de-vida: PDF/Word (campo «archivos», varios) o datos manuales
// (nombre, cedula, telefono, correo, texto). Las guarda como las del correo y lanza su análisis.
func (c *ControladorRRHH) ManejarCargarHojasVida(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCargaHojasVida)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "No se pudo leer el envío (¿pasa de 60 MB?)"})
		return
	}
	var archivos []agentes.ArchivoCV
	for _, fh := range r.MultipartForm.File["archivos"] {
		f, err := fh.Open()
		if err != nil {
			ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "No se pudo abrir " + fh.Filename})
			return
		}
		datos, err := io.ReadAll(io.LimitReader(f, 15<<20+1))
		f.Close()
		if err != nil || len(datos) > 15<<20 {
			ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": fh.Filename + " pasa de 15 MB"})
			return
		}
		archivos = append(archivos, agentes.ArchivoCV{Nombre: fh.Filename, Datos: datos})
	}
	manual := agentes.DatosManualesCV{
		Nombre: r.FormValue("nombre"), Cedula: r.FormValue("cedula"), Telefono: r.FormValue("telefono"),
		Correo: r.FormValue("correo"), Texto: r.FormValue("texto"),
	}
	res, err := c.agenteCorreo().AgregarHojasCargadas(r.Context(), archivos, manual)
	if err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if res.Agregadas > 0 {
		// Mismo camino que una hoja nueva del buzón: se registra la vacante y se analiza en segundo plano.
		go protegido("análisis de hojas de vida cargadas", func() {
			if c.servicioSincronizacion != nil && c.sincDB != nil {
				if v := c.vacanteCorreo(); v != nil {
					_ = c.servicioSincronizacion.PersistirOfertas(context.WithoutCancel(c.base), []ofertaConConteo{*v}, false)
				}
			}
			if !c.analizarYEsperar(c.base, ofertaCorreo()) {
				log.Printf("[auto] El análisis de las hojas de vida cargadas no terminó bien")
			}
		})
	}
	ResponderJSON(w, http.StatusOK, res)
}
