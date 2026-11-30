// consultacedulas imprime nombre, cédula y teléfono de una lista de cédulas.
// Solo lee (SELECT). Uso:
//
//	set RRHH_MYSQL_HOST=... RRHH_MYSQL_PUERTO=3306 RRHH_MYSQL_BASE=... RRHH_MYSQL_USUARIO=... RRHH_MYSQL_CLAVE=...
//	set RRHH_CLAVE_PSEUDONIMOS=... RRHH_CLAVE_CIFRADO=...
//	go run ./herramientas/consultacedulas 1023867319 1039198047 71768020
//
// Lee las mismas claves y tablas que la aplicación (ver almacen/claves.go).
package main

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
)

func clave(nombre string) ([]byte, error) {
	b, err := hex.DecodeString(strings.TrimSpace(os.Getenv(nombre)))
	if err != nil || len(b) != 32 {
		return nil, fmt.Errorf("%s debe tener 64 caracteres hexadecimales", nombre)
	}
	return b, nil
}

func main() {
	kp, err := clave("RRHH_CLAVE_PSEUDONIMOS")
	must(err)
	kc, err := clave("RRHH_CLAVE_CIFRADO")
	must(err)
	bloque, err := aes.NewCipher(kc)
	must(err)
	gcm, err := cipher.NewGCM(bloque)
	must(err)

	descifrar := func(datos []byte) (string, error) {
		n := gcm.NonceSize()
		if len(datos) < n+gcm.Overhead() {
			return "", errors.New("dato cifrado demasiado corto")
		}
		claro, err := gcm.Open(nil, datos[:n], datos[n:], nil)
		return string(claro), err
	}
	pseudonimo := func(cedula string) string {
		m := hmac.New(sha256.New, kp)
		m.Write([]byte(cedula))
		return hex.EncodeToString(m.Sum(nil))
	}

	cfg := mysql.NewConfig()
	cfg.User = os.Getenv("RRHH_MYSQL_USUARIO")
	cfg.Passwd = os.Getenv("RRHH_MYSQL_CLAVE")
	cfg.Net = "tcp"
	cfg.Addr = os.Getenv("RRHH_MYSQL_HOST") + ":" + os.Getenv("RRHH_MYSQL_PUERTO")
	cfg.DBName = os.Getenv("RRHH_MYSQL_BASE")
	cfg.ParseTime = true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	must(err)
	defer db.Close()

	cedulas := os.Args[1:]
	if len(cedulas) == 0 {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			cedulas = append(cedulas, sc.Text())
		}
	}

	fmt.Println("cedula\tnombre\tpostulacion\ttelefono")
	for _, bruta := range cedulas {
		ced := strings.TrimSpace(bruta)
		if ced == "" {
			continue
		}
		var cifrada []byte
		err := db.QueryRow(`SELECT cedula_cifrada FROM personas WHERE cedula_hmac = ?`, pseudonimo(ced)).Scan(&cifrada)
		if errors.Is(err, sql.ErrNoRows) {
			fmt.Printf("%s\t(no existe en personas)\t\t\n", ced)
			continue
		}
		must(err)
		if _, err := descifrar(cifrada); err != nil {
			fmt.Printf("%s\t(no se pudo descifrar la cédula: %v)\t\t\n", ced, err)
			continue
		}

		filas, err := db.Query(`
			SELECT po.id, COALESCE(pf.nombre, '')
			  FROM postulaciones po
			  JOIN personas pe ON pe.id = po.persona_id
			  LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
			 WHERE pe.cedula_hmac = ?`, pseudonimo(ced))
		must(err)
		type postulacion struct {
			id     []byte
			nombre string
		}
		var posts []postulacion
		for filas.Next() {
			var p postulacion
			must(filas.Scan(&p.id, &p.nombre))
			posts = append(posts, p)
		}
		must(filas.Err())
		filas.Close()

		for _, p := range posts {
			var tels []string
			cf, err := db.Query(`SELECT valor_cifrado FROM contactos_candidato WHERE postulacion_id = ? AND tipo = 'telefono'`, p.id)
			must(err)
			for cf.Next() {
				var cifrado []byte
				must(cf.Scan(&cifrado))
				t, err := descifrar(cifrado)
				if err != nil {
					t = "(no descifrable)"
				}
				tels = append(tels, t)
			}
			must(cf.Err())
			cf.Close()
			fmt.Printf("%s\t%s\t%x\t%s\n", ced, p.nombre, p.id, strings.Join(tels, " | "))
		}
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
