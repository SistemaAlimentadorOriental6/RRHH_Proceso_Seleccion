package orquestador

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// Pausas es la parte de la base de datos que atiende a los candidatos a los que les falta un dato.
// Es opcional: sin ella (o sin base de datos) un candidato sin cédula se cierra con una verificación
// pendiente, pero no se le pide nada.
type Pausas interface {
	// PausarPorDatos deja constancia de la pausa: intentos de búsqueda, contacto hallado y la
	// solicitud (sin enviarla). El candidato ya debe estar guardado.
	PausarPorDatos(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato, p modelos.PausaDatos) error
	// CedulaConocida devuelve la cédula de una postulación anterior de la misma persona (mismo
	// correo y nombre), o "" si no hay una sola respuesta clara.
	CedulaConocida(ctx context.Context, nombre, correo string) (string, error)
	// RegistrarReanudacion deja en la línea de tiempo cómo terminó una reanudación.
	RegistrarReanudacion(ctx context.Context, c *modelos.Candidato, resultado string) error
}

// textoHojaDeVida junta el texto de la ficha con el de la hoja de vida y el perfil impreso (lo que lee la
// IA). Las referencias se quitan de cada documento antes de unirlos: quitarlas del texto ya unido se
// llevaría lo que venga después, del documento siguiente.
func textoHojaDeVida(c *modelos.Candidato) string {
	partes := documentosHojaDeVida(c, true)
	for i := range partes {
		partes[i] = utilidades.QuitarReferencias(partes[i])
	}
	return strings.Join(partes, "\n")
}

// contactoPropio es el correo y el celular que se pueden guardar sin revisión humana (ver
// utilidades.ExtraerContactoPropio).
func contactoPropio(c *modelos.Candidato, cedula string, materializar bool) utilidades.ContactoCV {
	return utilidades.ExtraerContactoPropio(documentosHojaDeVida(c, materializar), cedula)
}

// documentosHojaDeVida devuelve, por separado, el texto de la ficha y el de cada archivo de la hoja de vida
// (sin repetir uno que ya esté). Con materializar en falso solo se leen los archivos que están en disco: no
// se vuelve a bajar de S3 lo que el guardado acaba de subir y borrar.
func documentosHojaDeVida(c *modelos.Candidato, materializar bool) []string {
	partes := []string{c.TextoPerfil}
	vistas := map[string]bool{}
	for _, ruta := range []string{c.RutaCVOriginal, c.RutaPDF, c.RutaPerfilPDF} {
		if ruta == "" || vistas[ruta] {
			continue
		}
		vistas[ruta] = true
		if !materializar {
			if _, err := os.Stat(ruta); err != nil {
				continue
			}
		}
		var texto string
		var err error
		switch strings.ToLower(filepath.Ext(ruta)) {
		case ".pdf":
			texto, err = utilidades.ExtraerTextoPDF(ruta)
		case ".docx":
			texto, err = utilidades.ExtraerTextoDocx(ruta)
		case ".doc":
			texto, err = utilidades.ExtraerTextoDoc(ruta)
		}
		if err == nil && texto != "" && !yaIncluido(strings.Join(partes, "\n"), texto) {
			partes = append(partes, texto)
		}
	}
	return partes
}

// yaIncluido dice si `texto` ya contiene el comienzo de `otro` (sin contar espacios): las hojas de vida del
// correo traen en el perfil el mismo texto del archivo, y pegarlo otra vez gasta el límite de la IA y le hace
// contar dos veces cada empleo.
func yaIncluido(texto, otro string) bool {
	otro = strings.Join(strings.Fields(otro), " ")
	return strings.Contains(strings.Join(strings.Fields(texto), " "), otro[:min(len(otro), 300)])
}

// cedulaDePostulacionPrevia busca si la misma persona ya se postuló antes y dejó su cédula, y
// anota el intento. Devuelve "" si no hay base de datos o no hay una respuesta clara.
func (a *Analizador) cedulaDePostulacionPrevia(c *modelos.Candidato) string {
	pausas, ok := a.persistencia.(Pausas)
	if !ok {
		return ""
	}
	hallada := ""
	defer func() {
		c.IntentosCedula = append(c.IntentosCedula, modelos.IntentoCedula{Metodo: "postulacion_previa", Hallada: hallada != ""})
	}()

	correo := contactoPropio(c, "", true).Correo // con el correo de otro se heredaría una cédula ajena
	if correo == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), plazoPersistencia)
	defer cancel()
	cedula, err := pausas.CedulaConocida(ctx, c.Nombre, correo)
	if err != nil {
		fmt.Printf("[!] No se pudo buscar la cédula en postulaciones anteriores: %v\n", err)
		return ""
	}
	hallada = cedula
	return cedula
}

// pausarPorDatos deja al candidato esperando los datos que solo él puede dar. No es un rechazo ni
// un error: queda "pendiente", con el motivo y los métodos que se probaron, y no se vuelve a leer
// de Computrabajo en los análisis siguientes. Si hay a quién escribirle se crea la solicitud.
func (a *Analizador) pausarPorDatos(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados) {
	contacto := contactoPropio(c, "", true)
	motivo := "Verificación pendiente: cédula no encontrada; se le pedirá al candidato que complete sus datos"
	c.EstadoProceso = modelos.EstadoEsperandoDatos
	if contacto.Correo == "" && contacto.Telefono == "" {
		c.EstadoProceso = modelos.EstadoSinContacto
		motivo = "Verificación pendiente: cédula no encontrada y la hoja de vida no trae correo ni celular para pedírsela"
	}
	c.ErrorProceso = "" // no es un error: un error haría reprocesar al candidato en cada análisis

	a.cerrarSinAptitud(c, carpetaOferta, acum, nil, []string{motivo}, true)

	if pausas, ok := a.persistencia.(Pausas); ok {
		ctx, cancel := context.WithTimeout(context.Background(), plazoPersistencia)
		defer cancel()
		err := pausas.PausarPorDatos(ctx, a.oferta, c, modelos.PausaDatos{
			Motivo: "cedula_no_encontrada", EtapaPausada: "adres", Correo: contacto.Correo, Telefono: contacto.Telefono,
		})
		if err != nil {
			a.etapa(c, "guardado", estadoError, "no se pudo registrar la pausa en la base de datos: "+err.Error(), 0)
		}
	}
}

// identidadDe compara el nombre del perfil con el titular que devolvió ADRES. hayTitular es falso
// si ADRES no devolvió a nadie (no se puede confirmar); confirmada solo es verdadera si el titular
// coincide con el nombre del perfil.
func identidadDe(c *modelos.Candidato) (confirmada, hayTitular bool) {
	r := c.ResultadoAdres
	if r == nil {
		return false, false
	}
	titular := strings.TrimSpace(r.Nombres + " " + r.Apellidos)
	if titular == "" {
		return false, false
	}
	return utilidades.NombresCoinciden(c.Nombre, titular, 2), true
}

// identidadEnRevision deja al candidato pendiente de una revisión manual: la cédula que se
// obtuvo sin verlo en su perfil no se pudo confirmar. No se rechaza: puede ser un error al digitar.
func (a *Analizador) identidadEnRevision(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados, hechas map[string]resultadoEtapa, hayTitular bool) {
	motivo := "Verificación pendiente: ADRES no encontró a nadie con la cédula declarada; revisar si se digitó bien"
	if hayTitular {
		motivo = "Verificación pendiente: el titular de la cédula declarada no coincide con el nombre del perfil; revisar"
	}
	// La cédula no se confirmó: no puede quedar bloqueada para su verdadero titular.
	a.liberarCedula(c)
	c.EstadoProceso = modelos.EstadoIdentidadEnRevision
	c.ErrorProceso = ""
	a.cerrarSinAptitud(c, carpetaOferta, acum, hechas, []string{motivo}, true)
}

// Reanudar continúa el análisis de un candidato que estaba en pausa y ya entregó su cédula,
// verificando la identidad con ADRES antes de aceptar el resultado.
func (a *Analizador) Reanudar(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) error {
	return a.ReanudarConIdentidad(ctx, oferta, c, true)
}

// ReanudarConIdentidad retoma el análisis desde la cédula; verificarIdentidad debe ser true cuando
// la cédula proviene del formulario del candidato y false en reanálisis de descartados (OrigenReanalisis).
func (a *Analizador) ReanudarConIdentidad(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato, verificarIdentidad bool) error {
	if a.val.Runt == nil || a.val.Simit == nil || a.val.Adres == nil {
		return errors.New("faltan las consultas RUNT, SIMIT y ADRES: son las que definen la idoneidad")
	}
	if len(soloDigitos(c.Cedula)) < 6 {
		return errors.New("el candidato no tiene cédula: no hay nada que reanudar")
	}
	a.oferta = oferta
	// Estaba en pausa sin dictamen: se evalúa con las reglas vigentes al reanudar.
	if err := a.fijarReglas(ctx, c, 0); err != nil {
		return err
	}

	baseDescargas := os.TempDir()
	if a.cfg != nil && a.cfg.DirectorioDescargas != "" {
		baseDescargas = a.cfg.DirectorioDescargas
	}
	carpetaOferta := filepath.Join(baseDescargas, agentes.LimpiarNombre(oferta.Titulo))
	c.CarpetaCandidato = carpetaDe(c, carpetaOferta)
	_ = os.MkdirAll(c.CarpetaCandidato, 0o755)

	omision, err := a.reservarCedula(ctx, c)
	if err != nil {
		return fmt.Errorf("no se pudo comprobar el historial de la cédula: %w", err)
	}
	if omision != nil {
		if omision.Propia {
			return ErrPersonaYaValidada
		}
		if omision.Motivo == modelos.OmisionValidacionEnCurso {
			return errors.New("la cédula se está validando en otra entrada; se reintenta más tarde")
		}
		a.omitir(c, omision, carpetaOferta, &acumuladorResultados{})
		return a.registrarReanudacion(c)
	}

	c.EstadoProceso, c.ErrorProceso, c.TipoErrorProceso, c.IntentosCedula = "", "", "", nil
	c.Genero, _ = a.determinarGenero(ctx, c)

	// El resultado se guarda en la base; no hay candidatos.json de la vacante que reescribir. Un descartado al
	// que se le da una segunda oportunidad puede no tener un género aceptado: se revisa como en procesar.
	if !c.Reglas.AceptaGenero(c.Genero) {
		a.descartar(c, carpetaOferta, &acumuladorResultados{}, nil, agentes.MotivoGenero(c.Genero, c.Reglas))
	} else {
		a.continuarDesdeCedula(ctx, c, carpetaOferta, &acumuladorResultados{}, verificarIdentidad)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	return a.registrarReanudacion(c)
}

func (a *Analizador) registrarReanudacion(c *modelos.Candidato) error {
	if pausas, ok := a.persistencia.(Pausas); ok {
		ctxBase, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := pausas.RegistrarReanudacion(ctxBase, c, resultadoDe(c)); err != nil {
			return fmt.Errorf("no se pudo registrar la reanudación: %w", err)
		}
	}
	return nil
}

// resultadoDe resume cómo quedó el candidato después de una reanudación.
func resultadoDe(c *modelos.Candidato) string {
	switch {
	case c.Omision != nil:
		return "omitido"
	case c.EstadoProceso == modelos.EstadoIdentidadEnRevision:
		return "identidad_en_revision"
	case c.EvaluacionIdoneidad != nil && c.EvaluacionIdoneidad.VerificacionPendiente:
		return "pendiente"
	case c.EsApto:
		return "apto"
	}
	return "no_apto"
}

// carpetaDe es la carpeta donde viven los archivos del candidato: la de los que ya tiene o, si no
// tiene ninguno, una nueva dentro de la carpeta de la vacante.
func carpetaDe(c *modelos.Candidato, carpetaOferta string) string {
	for _, ruta := range []string{c.RutaPDF, c.RutaCVOriginal, c.RutaPerfilPDF, c.RutaFoto} {
		if ruta != "" {
			return filepath.Dir(ruta)
		}
	}
	return filepath.Join(carpetaOferta, fmt.Sprintf("%d_%s", c.Indice, agentes.LimpiarNombre(c.Nombre)))
}
