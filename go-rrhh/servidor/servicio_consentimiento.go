package servidor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/almacenamiento"
	"go-rrhh/documentos"
)

const (
	carpetaProcesosCompletados     = "procesos-completados"
	carpetaConsentimientoInformado = "consentimiento-informado"
	archivoPDFConsentimiento       = "FT-RH-04-consentimiento-informado.pdf"
	plazoTrabajoPDFConsentimiento  = 4 * time.Minute
)

var (
	// ErrAlmacenS3NoConfigurado indica que el bucket S3 no está disponible y no se permite guardar en disco local.
	ErrAlmacenS3NoConfigurado = errors.New("el bucket de S3 no está configurado")
)

// generadorPDFConsentimiento encapsula la generación del formato FT-RH-04 en PDF.
type generadorPDFConsentimiento interface {
	GenerarPDF(ctx context.Context, con almacen.ConsentimientoInformado) ([]byte, error)
}

// almacenPDFConsentimiento segrega las operaciones de S3 necesarias para el PDF del consentimiento.
type almacenPDFConsentimiento interface {
	SubirPDFBytes(ctx context.Context, clave string, contenido []byte) error
	Abrir(ctx context.Context, clave string) (io.ReadCloser, error)
	Borrar(ctx context.Context, clave string) error
	URLObjeto(clave string) string
}

// generadorPDFConsentimientoLibreOffice llena la plantilla Word FT-RH-04 y la convierte a PDF con LibreOffice.
type generadorPDFConsentimientoLibreOffice struct {
	rutaLibreOffice string
}

func (g generadorPDFConsentimientoLibreOffice) GenerarPDF(ctx context.Context, con almacen.ConsentimientoInformado) ([]byte, error) {
	fecha := con.Fecha
	if t, err := time.Parse("2006-01-02", con.Fecha); err == nil {
		fecha = t.Format("02/01/2006")
	}
	// En la plantilla impresa x1 es la casilla de "Otro:" y x2 la de "Estudio de ingreso laboral".
	marca := func(si bool) string {
		if si {
			return "X"
		}
		return ""
	}
	doc, err := documentos.ConsentimientoWord(map[string]string{
		"lugar":          con.Lugar,
		"fecha":          fecha,
		"nombre_persona": strings.ToUpper(con.Nombre),
		"cedula_persona": con.Cedula,
		"x1":             marca(con.Proposito == "otro"),
		"x2":             marca(con.Proposito == "ingreso"),
		"resultado_cual": con.PropositoOtro,
	}, &documentos.Imagen{
		PNG:       con.FirmaPNG(),
		AnchoCm:   5,
		AltoMaxCm: documentos.AltoMaxFirmaCm,
		Etiqueta:  "Firma de " + con.Nombre,
	})
	if err != nil {
		return nil, fmt.Errorf("generando Word del consentimiento: %w", err)
	}
	return documentos.WordAPDF(ctx, documentos.RutaLibreOffice(g.rutaLibreOffice), doc)
}

// clavePDFConsentimiento construye la ruta en S3: <cédula>/procesos-completados/consentimiento-informado/FT-RH-04-consentimiento-informado.pdf.
func clavePDFConsentimiento(cedula string) string {
	return soloDigitos(cedula) + "/" + carpetaProcesosCompletados + "/" + carpetaConsentimientoInformado + "/" + archivoPDFConsentimiento
}

// claveDesdeURL extrae la clave de objeto de una URL de Amazon S3; devuelve "" si no es una URL válida.
func claveDesdeURL(urlS3 string) string {
	u, err := url.Parse(strings.TrimSpace(urlS3))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(u.Path, "/")
}

// ServicioConsentimiento coordina la validación, registro inmediato de la URL en MySQL y la generación/subida
// del PDF a S3 en segundo plano sin guardar archivos en disco local.
type ServicioConsentimiento struct {
	base      consentimientoBase
	generador generadorPDFConsentimiento
	nube      almacenPDFConsentimiento
	tareas    *sync.WaitGroup

	muProceso sync.Mutex
	enProceso map[string]chan struct{}
}

// NuevoServicioConsentimiento crea el servicio con sus dependencias inyectadas.
func NuevoServicioConsentimiento(
	base consentimientoBase,
	generador generadorPDFConsentimiento,
	nube almacenPDFConsentimiento,
	tareas *sync.WaitGroup,
) *ServicioConsentimiento {
	return &ServicioConsentimiento{
		base:      base,
		generador: generador,
		nube:      nube,
		tareas:    tareas,
		enProceso: map[string]chan struct{}{},
	}
}

// RegistrarYGuardarPDF valida el consentimiento, guarda únicamente la URL de S3 en MySQL para responder de
// inmediato al usuario y dispara en segundo plano la generación del PDF y su subida exclusiva a S3.
func (s *ServicioConsentimiento) RegistrarYGuardarPDF(
	ctx context.Context,
	usuarioID string,
	envio almacen.EnvioConsentimiento,
) (almacen.ConsentimientoInformado, error) {
	if s.base == nil {
		return almacen.ConsentimientoInformado{}, ErrBaseNoDisponible
	}
	if _, err := almacen.ValidarEnvioConsentimiento(&envio); err != nil {
		return almacen.ConsentimientoInformado{}, err
	}
	existente, err := s.base.ConsentimientoDe(ctx, envio.Cedula)
	if err != nil {
		return almacen.ConsentimientoInformado{}, err
	}
	if existente != nil {
		return *existente, nil
	}
	if s.nube == nil {
		return almacen.ConsentimientoInformado{}, ErrAlmacenS3NoConfigurado
	}

	clave := clavePDFConsentimiento(envio.Cedula)
	urlPDF := s.nube.URLObjeto(clave)

	guardado, err := s.base.GuardarConsentimiento(ctx, usuarioID, envio, urlPDF)
	if err != nil {
		return almacen.ConsentimientoInformado{}, err
	}

	// La firma PNG vive solo en memoria durante el trabajo en segundo plano; en MySQL quedó únicamente la URL de S3.
	borrador := almacen.ConsentimientoInformado{
		ID:            guardado.ID,
		Lugar:         almacen.LugarConsentimiento,
		Fecha:         envio.Fecha,
		Nombre:        envio.Nombre,
		Cedula:        envio.Cedula,
		Proposito:     envio.Proposito,
		PropositoOtro: envio.PropositoOtro,
		URLPDF:        urlPDF,
		Firma:         envio.Firma,
		FirmadoEn:     guardado.FirmadoEn,
	}
	s.encolarGeneracionYSubida(clave, urlPDF, borrador)
	return guardado, nil
}

func (s *ServicioConsentimiento) encolarGeneracionYSubida(clave, urlPDF string, borrador almacen.ConsentimientoInformado) {
	listo := make(chan struct{})
	s.muProceso.Lock()
	if s.enProceso == nil {
		s.enProceso = map[string]chan struct{}{}
	}
	if _, yaEnCurso := s.enProceso[clave]; yaEnCurso {
		s.muProceso.Unlock()
		return
	}
	s.enProceso[clave] = listo
	s.muProceso.Unlock()

	if s.tareas != nil {
		s.tareas.Add(1)
	}
	go func() {
		defer func() {
			s.muProceso.Lock()
			delete(s.enProceso, clave)
			s.muProceso.Unlock()
			close(listo)
			if s.tareas != nil {
				s.tareas.Done()
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), plazoTrabajoPDFConsentimiento)
		defer cancel()

		pdf, err := s.generador.GenerarPDF(ctx, borrador)
		if err != nil {
			log.Printf("[!] No se pudo generar en segundo plano el PDF del consentimiento (%s): %v", clave, err)
			return
		}
		if err := subirBytesConCupo(ctx, s.nube, clave, pdf); err != nil {
			log.Printf("[!] No se pudo subir en segundo plano el PDF del consentimiento a S3 (%s): %v", clave, err)
			return
		}
		log.Printf("[consentimiento] PDF guardado en S3: %s", urlPDF)
	}()
}

// esperarSiEnProceso aguarda a que termine la generación/subida en segundo plano de esa clave antes de leer de S3.
func (s *ServicioConsentimiento) esperarSiEnProceso(ctx context.Context, clave string) error {
	s.muProceso.Lock()
	listo := s.enProceso[clave]
	s.muProceso.Unlock()
	if listo == nil {
		return nil
	}
	select {
	case <-listo:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ObtenerPDF lee el PDF del consentimiento desde S3 usando la URL registrada en base de datos.
// Si el PDF aún se está generando en segundo plano, espera a que termine y lo entrega desde S3.
func (s *ServicioConsentimiento) ObtenerPDF(ctx context.Context, id string) (almacen.ConsentimientoInformado, io.ReadCloser, error) {
	if s.base == nil {
		return almacen.ConsentimientoInformado{}, nil, ErrBaseNoDisponible
	}
	con, err := s.base.ConsentimientoPorID(ctx, id)
	if err != nil {
		return almacen.ConsentimientoInformado{}, nil, err
	}
	if con == nil {
		return almacen.ConsentimientoInformado{}, nil, ErrNoEncontrado
	}

	clave := claveDesdeURL(con.URLPDF)
	if clave == "" {
		clave = clavePDFConsentimiento(con.Cedula)
	}

	if err := s.esperarSiEnProceso(ctx, clave); err != nil {
		return almacen.ConsentimientoInformado{}, nil, err
	}

	if s.nube != nil {
		lector, err := s.nube.Abrir(ctx, clave)
		if err == nil {
			return *con, lector, nil
		}
		if !errors.Is(err, almacenamiento.ErrObjetoNoEncontrado) {
			log.Printf("[!] No se pudo leer %s de S3: %v", clave, err)
		}
	}

	// Solo se regenera si es un registro heredado que todavía conserva la firma PNG; los nuevos viven únicamente en S3.
	if len(con.FirmaPNG()) == 0 {
		if s.nube == nil {
			return almacen.ConsentimientoInformado{}, nil, ErrAlmacenS3NoConfigurado
		}
		return almacen.ConsentimientoInformado{}, nil, ErrNoEncontrado
	}

	pdf, err := s.generador.GenerarPDF(ctx, *con)
	if err != nil {
		return almacen.ConsentimientoInformado{}, nil, err
	}
	if s.nube != nil {
		if err := subirBytesConCupo(ctx, s.nube, clave, pdf); err != nil {
			log.Printf("[!] No se pudo respaldar en S3 el PDF del consentimiento (%s): %v", clave, err)
		} else {
			log.Printf("[consentimiento] PDF respaldado en S3: %s", clave)
		}
	}
	return *con, io.NopCloser(bytes.NewReader(pdf)), nil
}

func subirBytesConCupo(ctx context.Context, nube almacenPDFConsentimiento, clave string, contenido []byte) error {
	select {
	case cupoS3 <- struct{}{}:
		defer func() { <-cupoS3 }()
	case <-time.After(esperaCupoS3):
		return errServidorOcupado
	case <-ctx.Done():
		return ctx.Err()
	}
	return nube.SubirPDFBytes(ctx, clave, contenido)
}
