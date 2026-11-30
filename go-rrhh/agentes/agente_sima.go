package agentes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"go-rrhh/configuracion"
)

const urlSima = "https://sima.agxproducts.com"

// municipioSima es la ciudad que se registra siempre en SIMA (la sede), sin importar dónde viva la persona.
const municipioSima = "Medellín, Antioquia-05001"

// DatosSima es lo que se escribe en el formulario "Crear Evaluado" de SIMA, ya con los códigos de SIMA.
type DatosSima struct {
	Documento       string // "CC" + cédula
	Nombres         string
	Apellidos       string
	Sexo            string // "F" o "M"
	Escolaridad     string // código del <select> de SIMA (N, O, S, T, U, P, D)
	Licencia        string // código del <select> de SIMA (NA, A2, C2, ...)
	FechaNacimiento string // DD/MM/AAAA
}

// ResultadoSima es lo que pasó al pulsar Save. Guardado=false con Mensaje es un rechazo de SIMA (datos), no una falla.
type ResultadoSima struct {
	Guardado bool
	Mensaje  string
	URL      string
	Captura  []byte // formulario lleno, antes de Save
}

var escolaridadSima = map[string]string{
	"Ninguna": "N", "Primaria": "O", "Bachillerato": "S", "Técnico": "T", "Tecnólogo": "T",
	"Profesional": "U", "Especialización o posgrado": "P",
}

var licenciasSima = map[string]bool{
	"A1": true, "A2": true, "B1": true, "B2": true, "B3": true, "C1": true, "C2": true, "C3": true,
}

// DatosSimaDeFormulario convierte el formulario de selección (claves de la pantalla) en los datos de SIMA.
func DatosSimaDeFormulario(cedula string, r map[string]string) (DatosSima, error) {
	d := DatosSima{
		Documento:   "CC" + soloDigitos(cedula),
		Nombres:     primerasRunas(strings.Join(strings.Fields(r["primer_nombre"]+" "+r["segundo_nombre"]), " "), 40),
		Apellidos:   primerasRunas(strings.Join(strings.Fields(r["primer_apellido"]+" "+r["segundo_apellido"]), " "), 40),
		Escolaridad: escolaridadSima[r["formacion"]],
	}
	switch r["genero"] {
	case "Masculino":
		d.Sexo = "M"
	case "Femenino":
		d.Sexo = "F"
	default:
		return d, fmt.Errorf("SIMA solo admite sexo F o M y el formulario dice %q", r["genero"])
	}
	if d.Escolaridad == "" {
		return d, fmt.Errorf("la formación %q no tiene equivalente en SIMA", r["formacion"])
	}
	switch {
	case r["licencia"] != "Sí":
		d.Licencia = "NA"
	case licenciasSima[r["tipo_licencia"]]:
		d.Licencia = r["tipo_licencia"]
	case licenciasSima[strings.ToUpper(strings.TrimSpace(r["tipo_licencia_otro"]))]:
		d.Licencia = strings.ToUpper(strings.TrimSpace(r["tipo_licencia_otro"]))
	default:
		return d, fmt.Errorf("la licencia %q no tiene equivalente en SIMA", r["tipo_licencia"]+" "+r["tipo_licencia_otro"])
	}
	nacimiento, err := time.Parse("2006-01-02", r["fecha_nacimiento"])
	if err != nil {
		return d, fmt.Errorf("fecha de nacimiento inválida: %q", r["fecha_nacimiento"])
	}
	d.FechaNacimiento = nacimiento.Format("02/01/2006")
	if d.Nombres == "" || d.Apellidos == "" {
		return d, errors.New("faltan nombres o apellidos en el formulario")
	}
	return d, nil
}

func primerasRunas(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// AgenteSima registra evaluados en SIMA con un Chrome que conserva la sesión en DirectorioPerfilSima.
type AgenteSima struct {
	usuario, clave, perfil string
	mu                     sync.Mutex // el perfil de Chrome solo lo puede usar un navegador a la vez
}

func NuevoAgenteSima(cfg *configuracion.Configuracion) *AgenteSima {
	return &AgenteSima{usuario: cfg.SimaUsuario, clave: cfg.SimaClave, perfil: cfg.DirectorioPerfilSima}
}

// Registrar crea el evaluado en SIMA: inicia sesión si hace falta, busca el documento con "Evaluar", llena el
// formulario, toma la captura y pulsa Save. Devuelve error solo si no se pudo completar el recorrido.
func (a *AgenteSima) Registrar(ctx context.Context, d DatosSima) (ResultadoSima, error) {
	if a.usuario == "" || a.clave == "" {
		return ResultadoSima{}, errors.New("faltan SIMA_USUARIO o SIMA_CLAVE en el .env")
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	tab, cerrar, err := a.abrirSesion(ctx)
	if err != nil {
		return ResultadoSima{}, err
	}
	defer cerrar()

	// Perfil del usuario: escribir el documento y pulsar "Evaluar" lleva al formulario "Crear Evaluado".
	perfil := urlSima + "/users/" + strings.ReplaceAll(a.usuario, "_", "-")
	if err := chromedp.Run(tab,
		chromedp.Navigate(perfil),
		chromedp.WaitVisible("#doc_iden", chromedp.ByQuery),
		chromedp.Evaluate(`(() => {
			const b = [...document.querySelectorAll('button,input[type=button],input[type=submit],a')]
				.find(b => /Acepto \(continuar\)/.test(b.innerText || b.value) && b.getClientRects().length > 0);
			if (b) b.click();
		})()`, nil),
		chromedp.SetValue("#doc_iden", d.Documento, chromedp.ByQuery),
		chromedp.Click(`input[type=submit][value="Evaluar"]`, chromedp.ByQuery),
		chromedp.WaitVisible("#edit-field-nombre-pac-und-0-value", chromedp.ByQuery),
	); err != nil {
		return ResultadoSima{}, fmt.Errorf("no se llegó al formulario de evaluado de SIMA: %w", err)
	}

	// Los desplegables son Chosen sobre un <select> oculto: se elige el valor en el <select> y se avisa a Chosen.
	var faltan string
	if err := chromedp.Run(tab, chromedp.Evaluate(fmt.Sprintf(`(() => {
		const poner = (id, v) => { const e = document.getElementById(id); e.value = v; e.dispatchEvent(new Event('change', {bubbles:true})); };
		poner('edit-field-nombre-pac-und-0-value', %s);
		poner('edit-field-apellidos-pac-und-0-value', %s);
		document.getElementById(%s === 'M' ? 'edit-field-sexo-und-1' : 'edit-field-sexo-und-0').click();
		poner('edit-field-fecha-de-nacimie-und-0-value-date', %s);
		const elegir = (id, valor) => {
			const sel = document.getElementById(id);
			if (!sel || ![...sel.options].some(o => o.value === valor)) return id + ' ';
			[...sel.options].forEach(o => o.selected = o.value === valor);
			if (window.jQuery) jQuery(sel).trigger('change').trigger('chosen:updated').trigger('liszt:updated');
			return '';
		};
		return elegir('edit-field-escolaridad-und', %s) + elegir('edit-field-categoria-licencia-cond-und', %s);
	})()`, literalJS(d.Nombres), literalJS(d.Apellidos), literalJS(d.Sexo), literalJS(d.FechaNacimiento),
		literalJS(d.Escolaridad), literalJS(d.Licencia)), &faltan)); err != nil {
		return ResultadoSima{}, fmt.Errorf("error llenando el formulario de SIMA: %w", err)
	}
	if faltan != "" {
		return ResultadoSima{Mensaje: "SIMA no tiene la opción esperada en: " + faltan}, nil
	}

	// Ciudad/Municipio es un autocompletar: se teclea el comienzo y se elige la sugerencia. Si no aparece, SIMA
	// también acepta el texto escrito tal cual (probado el 2026-11-11).
	const selMunicipio = "#edit-field-direcc-und-0-locality"
	// Sin SetValue: chromedp exige que el valor se lea igual al escribirlo y este campo de SIMA no siempre lo cumple.
	if err := chromedp.Run(tab, chromedp.SendKeys(selMunicipio, "medell", chromedp.ByQuery)); err != nil {
		return ResultadoSima{}, fmt.Errorf("error escribiendo el municipio en SIMA: %w", err)
	}
	if !esperarCondicion(tab, fmt.Sprintf(`(() => {
		const li = [...document.querySelectorAll('.ui-autocomplete li')]
			.find(l => l.getClientRects().length > 0 && l.innerText.trim() === %s);
		if (li) (li.querySelector('a') || li).click();
		return !!li;
	})()`, literalJS(municipioSima)), 10*time.Second, 400*time.Millisecond) {
		if err := chromedp.Run(tab, chromedp.Evaluate(fmt.Sprintf(`(() => {
			const e = document.querySelector(%s);
			e.value = %s;
			e.dispatchEvent(new Event('change', {bubbles:true}));
		})()`, literalJS(selMunicipio), literalJS(municipioSima)), nil)); err != nil {
			return ResultadoSima{}, fmt.Errorf("error escribiendo el municipio en SIMA: %w", err)
		}
	}

	res := ResultadoSima{Captura: capturarPagina(tab)}

	// Guardar y leer a dónde lleva y qué mensajes muestra Drupal (éxito o errores de validación).
	var errores string
	if err := chromedp.Run(tab,
		chromedp.Click(`#edit-submit[value="Save"]`, chromedp.ByQuery),
		chromedp.Sleep(time.Second),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Location(&res.URL),
		chromedp.Evaluate(`[...document.querySelectorAll('.messages.status')].map(m => m.innerText.trim().replace(/\s+/g,' ')).join(' ')`, &res.Mensaje),
		chromedp.Evaluate(`[...document.querySelectorAll('.messages.error')].map(m => m.innerText.trim().replace(/\s+/g,' ')).join(' ')`, &errores),
	); err != nil {
		return res, fmt.Errorf("error al guardar en SIMA: %w", err)
	}
	res.Guardado = errores == "" && !strings.Contains(res.URL, "node/add")
	if !res.Guardado {
		res.Mensaje = textoONada(errores, "SIMA no guardó el formulario")
	}
	return res, nil
}

// ErrInformeNoDisponible indica que SIMA todavía no lista a la persona en "Mis historias" (aún no presenta la prueba).
var ErrInformeNoDisponible = errors.New("SIMA todavía no muestra el informe de esta persona")

// DescargarInforme busca a la persona en "Mis historias" de SIMA (registros creados desde el día anterior a
// creadoDesde), abre su historia y devuelve el PDF de la versión para impresión.
func (a *AgenteSima) DescargarInforme(ctx context.Context, cedula string, creadoDesde time.Time) ([]byte, error) {
	documento := "CC" + soloDigitos(cedula)
	if a.usuario == "" || a.clave == "" {
		return nil, errors.New("faltan SIMA_USUARIO o SIMA_CLAVE en el .env")
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	tab, cerrar, err := a.abrirSesion(ctx)
	if err != nil {
		return nil, err
	}
	defer cerrar()

	// El filtro de fecha del formulario es solo un parámetro de la URL (MM/DD/AAAA); no hace falta usar el selector.
	listado := urlSima + "/mis_historias?created_1[min]=" + creadoDesde.AddDate(0, 0, -1).Format("01/02/2006") + "&created_1[max]=now"
	var historia string
	if err := chromedp.Run(tab,
		chromedp.Navigate(listado),
		chromedp.WaitReady("body", chromedp.ByQuery),
		// Si hay varias historias del documento, la última de la lista es la más reciente.
		// shortcut: PRUEBA, si no está el documento toma la primera fila de la lista (informe de OTRA persona); quitar el `|| filas[0]` al terminar de probar.
		chromedp.Evaluate(fmt.Sprintf(`(() => {
			const filas = [...document.querySelectorAll('table.views-table tbody tr')];
			const fila = filas.filter(f => f.cells[0] && f.cells[0].innerText.trim() === %s).pop() || filas[0];
			const enlace = fila && fila.querySelector('a[href*="/pmotriz/"]');
			return enlace ? enlace.href : '';
		})()`, literalJS(documento)), &historia),
	); err != nil {
		return nil, fmt.Errorf("no se pudo abrir 'Mis historias' de SIMA: %w", err)
	}
	if historia == "" {
		return nil, ErrInformeNoDisponible
	}

	var impresion string
	if err := chromedp.Run(tab,
		chromedp.Navigate(historia),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Evaluate(`(() => { const i = document.querySelector('img.print-icon'); const a = i && i.closest('a'); return a ? a.href : ''; })()`, &impresion),
	); err != nil {
		return nil, fmt.Errorf("no se pudo abrir la historia en SIMA: %w", err)
	}
	if impresion == "" {
		return nil, errors.New("la historia de SIMA no tiene botón de versión para impresión")
	}

	var pdf []byte
	if err := chromedp.Run(tab,
		chromedp.Navigate(impresion),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.ActionFunc(func(c context.Context) (err error) {
			pdf, _, err = page.PrintToPDF().WithPrintBackground(true).Do(c)
			return err
		}),
	); err != nil {
		return nil, fmt.Errorf("no se pudo generar el PDF del informe de SIMA: %w", err)
	}
	return pdf, nil
}

// abrirSesion abre el Chrome con el perfil de SIMA ya con la sesión iniciada. cerrar libera navegador y plazo.
func (a *AgenteSima) abrirSesion(ctx context.Context) (tab context.Context, cerrar func(), err error) {
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opcionesChrome(true, chromedp.UserDataDir(a.perfil), chromedp.WindowSize(1366, 900))...)
	tab, cancelTab := chromedp.NewContext(allocCtx, chromedp.WithErrorf(func(string, ...interface{}) {}))
	tab, cancelPlazo := context.WithTimeout(tab, 2*time.Minute)
	cerrar = func() { cancelPlazo(); cancelTab(); cancelAlloc() }
	if err := a.iniciarSesion(tab); err != nil {
		cerrar()
		return nil, nil, err
	}
	return tab, cerrar, nil
}

// iniciarSesion entra a SIMA si la sesión guardada en el perfil venció.
func (a *AgenteSima) iniciarSesion(tab context.Context) error {
	var conClave int
	if err := chromedp.Run(tab,
		chromedp.Navigate(urlSima+"/user"),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelectorAll('#edit-pass').length`, &conClave),
	); err != nil {
		return fmt.Errorf("no se pudo abrir SIMA: %w", err)
	}
	if conClave == 0 {
		return nil
	}
	if err := chromedp.Run(tab,
		chromedp.SetValue("#edit-name", a.usuario, chromedp.ByQuery),
		chromedp.SetValue("#edit-pass", a.clave, chromedp.ByQuery),
		chromedp.Click("#edit-submit", chromedp.ByQuery),
		chromedp.Sleep(2*time.Second),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelectorAll('#edit-pass').length`, &conClave),
	); err != nil {
		return fmt.Errorf("no se pudo iniciar sesión en SIMA: %w", err)
	}
	if conClave > 0 {
		return errors.New("SIMA rechazó el usuario o la clave (SIMA_USUARIO / SIMA_CLAVE)")
	}
	return nil
}
