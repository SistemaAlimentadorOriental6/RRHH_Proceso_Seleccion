package utilidades

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
)

// ClaveFicha identifica la postulación de una ficha de Computrabajo (oi = oferta, ims = postulación)
// o una hoja de vida del correo. Normaliza espacios, mayúsculas de ruta/esquema y el orden de
// parámetros para evitar falsos negativos de caché entre variantes de la misma URL.
func ClaveFicha(raw string) string {
	limpia := strings.TrimSpace(raw)
	if limpia == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(limpia), "correo:") {
		return strings.ToLower(limpia)
	}
	u, err := url.Parse(limpia)
	if err != nil {
		return limpia
	}
	q := u.Query()
	ims := strings.TrimSpace(q.Get("ims"))
	ruta := strings.ToLower(strings.TrimRight(u.Path, "/"))
	if ruta == "" && u.Path != "" {
		ruta = "/"
	}
	if ims != "" {
		oi := strings.TrimSpace(q.Get("oi"))
		return ruta + "?oi=" + oi + "&ims=" + ims
	}
	u.Fragment = ""
	if u.Scheme != "" || u.Host != "" {
		u.Scheme = strings.ToLower(u.Scheme)
		u.Host = strings.ToLower(u.Host)
		if u.Path != "/" {
			u.Path = strings.TrimRight(u.Path, "/")
		}
		if len(q) > 0 {
			u.RawQuery = q.Encode()
		}
		return u.String()
	}
	return limpia
}

// HashClaveFicha devuelve la huella SHA-256 en hexadecimal de ClaveFicha(raw),
// apta para índices UNIQUE acotados en MariaDB/MySQL.
func HashClaveFicha(raw string) string {
	clave := ClaveFicha(raw)
	if clave == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(clave))
	return hex.EncodeToString(sum[:])
}

// HashTextoNormalizado devuelve SHA-256 hex del texto en minúsculas y sin espacios extremos,
// útil para coincidir contra registros backfilleados antes de normalizar parámetros.
func HashTextoNormalizado(raw string) string {
	limpio := strings.ToLower(strings.TrimSpace(raw))
	if limpio == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(limpio))
	return hex.EncodeToString(sum[:])
}
