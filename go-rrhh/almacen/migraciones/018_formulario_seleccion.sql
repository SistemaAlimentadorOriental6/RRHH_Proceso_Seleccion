-- 018_formulario_seleccion.sql
-- Formulario de selección (entrevista de información personal) que diligencia el candidato o RRHH.
--
--   departamentos / municipios   catálogo DIVIPOLA. Se carga con `go run . -cargar-divipola` (datos.gov.co), no aquí.
--   cargos_seleccion             cargos a los que se postula (se siembran abajo)
--   eps_seleccion                EPS (se siembran abajo; "Otro" usa eps_otro)
--   fondos_pension               fondos de pensión (se siembran abajo)
--   formularios_seleccion        una respuesta por persona, enlazada a sus catálogos, a su postulación (si la tiene)
--                                y a la cuenta que la registró. La cédula se guarda cifrada, con su HMAC para buscarla.
--
-- Las respuestas que solo aplican con otra (p. ej. el tipo de licencia si no tiene licencia) quedan en NULL.
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS departamentos (
  codigo CHAR(2)     NOT NULL,
  nombre VARCHAR(80) NOT NULL,
  PRIMARY KEY (codigo)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS municipios (
  codigo              CHAR(5)     NOT NULL,
  departamento_codigo CHAR(2)     NOT NULL,
  nombre              VARCHAR(120) NOT NULL,
  PRIMARY KEY (codigo),
  KEY ix_municipios_departamento (departamento_codigo),
  CONSTRAINT fk_municipios_departamento FOREIGN KEY (departamento_codigo) REFERENCES departamentos (codigo)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS cargos_seleccion (
  nombre VARCHAR(60)       NOT NULL,
  orden  TINYINT UNSIGNED  NOT NULL,
  PRIMARY KEY (nombre)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO cargos_seleccion (nombre, orden) VALUES
  ('APRENDIZ ALMACEN', 1), ('APRENDIZ MANTENIMIENTO', 2), ('APRENDIZ OPERACIONES', 3), ('APRENDIZ RECURSOS HUMANOS', 4),
  ('APRENDIZ SISTEMA DE GESTION INTEGRAL', 5), ('AUXILIAR DE ALMACEN', 6), ('AUXILIAR DE FLOTA', 7),
  ('AUXILIAR DE INTEGRACION', 8), ('AUXILIAR DE MANTENIMIENTO Y RECEPCION DE FLOTA', 9), ('AUXILIAR DE SERVICIO', 10),
  ('AUXILIAR DE SERVICIOS', 11), ('AUXILIAR DE SERVICIOS GENERALES', 12), ('FIBRERO', 13), ('INSPECTOR DE CALIDAD', 14),
  ('LAVADOR', 15), ('LIDER DE MANTENIMIENTO', 16), ('LIDER DE SERVICIO', 17), ('OFICIAL', 18), ('OPERADOR', 19),
  ('OPERADOR DE ALISTAMIENTO', 20), ('OPERADOR DE DIAGNOSTICO', 21), ('OPERADOR EN FORMACION', 22), ('OPERADOR MASTER', 23),
  ('PRACTICANTE', 24), ('PROMOTOR', 25), ('REGULADOR VIA', 26), ('TECNICO CARROCERO', 27), ('TECNICO CARROCERO SOLDADOR', 28),
  ('TECNICO CMO SENIOR', 29), ('TECNICO ELECTRICO Y ELECTRONICO', 30), ('TECNICO ELECTROMECANICO', 31),
  ('TECNICO EN FORMACION', 32), ('TECNICO EN LLANTAS', 33), ('TECNICO NEUMATICO Y DE FRENOS', 34),
  ('TECNICO REMANUFACTURA', 35), ('SEMILLERO', 36), ('Otro', 37)
ON DUPLICATE KEY UPDATE orden = VALUES(orden);

CREATE TABLE IF NOT EXISTS eps_seleccion (
  nombre VARCHAR(60)      NOT NULL,
  orden  TINYINT UNSIGNED NOT NULL,
  PRIMARY KEY (nombre)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO eps_seleccion (nombre, orden) VALUES
  ('SURA', 1), ('NUEVA EPS', 2), ('SALUD TOTAL', 3), ('SANITAS', 4), ('COOSALUD', 5), ('MUTUALSER', 6), ('Otro', 7)
ON DUPLICATE KEY UPDATE orden = VALUES(orden);

CREATE TABLE IF NOT EXISTS fondos_pension (
  nombre VARCHAR(40)      NOT NULL,
  orden  TINYINT UNSIGNED NOT NULL,
  PRIMARY KEY (nombre)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO fondos_pension (nombre, orden) VALUES
  ('PROTECCION', 1), ('PORVENIR', 2), ('COLFONDOS', 3), ('COLPENSIONES', 4), ('APRENDIZ', 5), ('SKANDIA', 6), ('NO TIENE AFP', 7)
ON DUPLICATE KEY UPDATE orden = VALUES(orden);

CREATE TABLE IF NOT EXISTS formularios_seleccion (
  id                       BINARY(16)       NOT NULL,
  postulacion_id           BINARY(16)       NULL,           -- la postulación de la cuenta, si la hay
  registrado_por           BINARY(16)       NULL,           -- la cuenta que lo diligenció
  cedula_hmac              CHAR(64)         NOT NULL,       -- HMAC de la cédula: una persona, un formulario
  cedula_cifrada           VARBINARY(256)   NOT NULL,
  primer_apellido          VARCHAR(80)      NOT NULL,
  segundo_apellido         VARCHAR(80)      NULL,
  primer_nombre            VARCHAR(80)      NOT NULL,
  segundo_nombre           VARCHAR(80)      NULL,
  nombres_completos        VARCHAR(200)     NOT NULL,
  departamento_expedicion  CHAR(2)          NOT NULL,
  ciudad_expedicion        CHAR(5)          NOT NULL,
  fecha_expedicion         DATE             NOT NULL,
  fecha_nacimiento         DATE             NOT NULL,
  edad                     TINYINT UNSIGNED NOT NULL,
  departamento_nacimiento  CHAR(2)          NOT NULL,
  ciudad_nacimiento        CHAR(5)          NOT NULL,
  rh                       VARCHAR(3)       NOT NULL,
  estado_civil             VARCHAR(20)      NOT NULL,
  genero                   VARCHAR(20)      NOT NULL,
  orientacion              VARCHAR(30)      NOT NULL,
  orientacion_otro         VARCHAR(120)     NULL,
  victima_conflicto        VARCHAR(30)      NOT NULL,
  grupo_etnico             TINYINT(1)       NOT NULL,
  grupo_etnico_cual        VARCHAR(120)     NULL,
  discapacidad             TINYINT(1)       NOT NULL,
  discapacidad_tipo        VARCHAR(20)      NULL,
  discapacidad_otro        VARCHAR(120)     NULL,
  certificado_discapacidad TINYINT(1)       NULL,
  cargo                    VARCHAR(60)      NOT NULL,
  cargo_otro               VARCHAR(120)     NULL,
  celular                  VARCHAR(16)      NOT NULL,
  correo                   VARCHAR(254)     NOT NULL,
  direccion                VARCHAR(200)     NOT NULL,
  barrio                   VARCHAR(120)     NOT NULL,
  estrato                  TINYINT UNSIGNED NOT NULL,
  departamento_residencia  CHAR(2)          NOT NULL,
  ciudad_residencia        CHAR(5)          NOT NULL,
  formacion                VARCHAR(40)      NOT NULL,
  estudia                  TINYINT(1)       NOT NULL,
  estudia_detalle          VARCHAR(200)     NULL,
  transporte               VARCHAR(30)      NOT NULL,
  licencia                 TINYINT(1)       NOT NULL,
  tipo_licencia            VARCHAR(10)      NULL,
  tipo_licencia_otro       VARCHAR(60)      NULL,
  vigencia_licencia        DATE             NULL,
  comparendos              TINYINT(1)       NOT NULL,
  cuanto_debe              VARCHAR(30)      NOT NULL,
  acuerdo_pago             VARCHAR(20)      NOT NULL,
  con_quien_vive           VARCHAR(200)     NOT NULL,
  tiene_hijos              TINYINT(1)       NOT NULL,
  cuantos_hijos            TINYINT UNSIGNED NULL,
  como_se_entero           VARCHAR(40)      NOT NULL,
  como_se_entero_otro      VARCHAR(120)     NULL,
  recomendado_por          VARCHAR(200)     NULL,
  eps                      VARCHAR(60)      NOT NULL,
  eps_otro                 VARCHAR(120)     NULL,
  fondo_pension            VARCHAR(40)      NOT NULL,
  enfermedad               TINYINT(1)       NOT NULL,
  enfermedad_cual          VARCHAR(200)     NULL,
  medicamento              TINYINT(1)       NOT NULL,
  medicamento_cual         VARCHAR(200)     NULL,
  cirugia                  TINYINT(1)       NOT NULL,
  cirugia_cual             VARCHAR(200)     NULL,
  talla_camisa             VARCHAR(3)       NOT NULL,
  talla_pantalon           TINYINT UNSIGNED NOT NULL,
  talla_botas              TINYINT UNSIGNED NOT NULL,
  familiares_sao6          TINYINT(1)       NOT NULL,
  registrado_en            DATETIME(3)      NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_formulario_cedula (cedula_hmac),
  KEY ix_formulario_postulacion (postulacion_id),
  CONSTRAINT ck_formulario_estrato CHECK (estrato BETWEEN 1 AND 6),
  CONSTRAINT fk_formulario_postulacion  FOREIGN KEY (postulacion_id)        REFERENCES postulaciones (id) ON DELETE SET NULL,
  CONSTRAINT fk_formulario_usuario      FOREIGN KEY (registrado_por)        REFERENCES usuarios (id) ON DELETE SET NULL,
  CONSTRAINT fk_formulario_dep_exp      FOREIGN KEY (departamento_expedicion) REFERENCES departamentos (codigo),
  CONSTRAINT fk_formulario_ciu_exp      FOREIGN KEY (ciudad_expedicion)     REFERENCES municipios (codigo),
  CONSTRAINT fk_formulario_dep_nac      FOREIGN KEY (departamento_nacimiento) REFERENCES departamentos (codigo),
  CONSTRAINT fk_formulario_ciu_nac      FOREIGN KEY (ciudad_nacimiento)     REFERENCES municipios (codigo),
  CONSTRAINT fk_formulario_dep_res      FOREIGN KEY (departamento_residencia) REFERENCES departamentos (codigo),
  CONSTRAINT fk_formulario_ciu_res      FOREIGN KEY (ciudad_residencia)     REFERENCES municipios (codigo),
  CONSTRAINT fk_formulario_cargo        FOREIGN KEY (cargo)                 REFERENCES cargos_seleccion (nombre),
  CONSTRAINT fk_formulario_eps          FOREIGN KEY (eps)                   REFERENCES eps_seleccion (nombre),
  CONSTRAINT fk_formulario_fondo        FOREIGN KEY (fondo_pension)         REFERENCES fondos_pension (nombre)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (18, '018_formulario_seleccion', UTC_TIMESTAMP(3));
