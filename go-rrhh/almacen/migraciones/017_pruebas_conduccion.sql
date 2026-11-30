-- 017_pruebas_conduccion.sql
-- Formato de la prueba técnica de conducción (PESV) que RRHH diligencia para cada persona citada.
--
--   criterios_conduccion          catálogo de los 19 criterios de evaluación (se siembra abajo)
--   estados_emocionales           catálogo de los estados que se observan a simple vista (se siembra abajo)
--   pruebas_tecnicas_conduccion   un formato por postulación: la clave única evita duplicarlo
--   prueba_conduccion_criterios   SI / NO de cada criterio en cada formato
--   prueba_conduccion_estados     estados observados en cada formato
--
-- La cédula no se guarda aquí: se valida contra la de la persona (personas.cedula_cifrada) al registrar.
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS criterios_conduccion (
  numero TINYINT UNSIGNED NOT NULL,
  texto  VARCHAR(300)     NOT NULL,
  PRIMARY KEY (numero)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO criterios_conduccion (numero, texto) VALUES
  (1,  'Asume y Conserva una postura adecuada para operar.'),
  (2,  'Utiliza siempre el cinturón de seguridad.'),
  (3,  'Aplica apertura y cierre de puertas oportunamente'),
  (4,  'Arranca el vehículo sin dejarlo devolver.'),
  (5,  'Arranca el vehículo sin dejarlo apagar.'),
  (6,  'Ubica y mantiene las manos correctamente sobre el volante de dirección (9:15 - 10:10)'),
  (7,  'Efectúa aceleraciones suaves, progresivas y constantes.'),
  (8,  'Realiza cambios progresivos y regresivos correctamente'),
  (9,  'Los movimientos del volante de dirección son realizados con oportunidad.'),
  (10, 'Conserva la velocidad adecuada según el tramo y/o Estado del patio (VEL MAX. 5KM/H)'),
  (11, 'Usa los espejos internos y externos de manera adecuada y constante.'),
  (12, 'Efectúa un frenado suave.'),
  (13, 'Aproxima a los delineadores con una distancia y alineación correctas.'),
  (14, 'Utiliza la señal acústica del vehículo (pito) sólo cuando es estrictamente necesario.'),
  (15, 'Evita las arrancadas fuertes en cercanía de obstáculos.'),
  (16, 'Efectúa maniobras en reversa correctamente utilizando adecuadamente los espejos retrovisores.'),
  (17, 'Obedece correctamente a las Indicaciones del Instructor.'),
  (18, 'Uso correcto del lenguaje de luces (direccionales, intermitentes).'),
  (19, 'Aplica el freno de estacionamiento siempre que se va a levantar de la silla del operador.')
ON DUPLICATE KEY UPDATE texto = VALUES(texto);

CREATE TABLE IF NOT EXISTS estados_emocionales (
  codigo VARCHAR(20)      NOT NULL,
  orden  TINYINT UNSIGNED NOT NULL,
  PRIMARY KEY (codigo)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO estados_emocionales (codigo, orden) VALUES
  ('Ansioso', 1), ('Cansado', 2), ('Confiado', 3), ('Nervioso', 4),
  ('Desconcentrado', 5), ('Inseguro', 6), ('Desatento', 7), ('Normal', 8)
ON DUPLICATE KEY UPDATE orden = VALUES(orden);

CREATE TABLE IF NOT EXISTS pruebas_tecnicas_conduccion (
  id                   BINARY(16)       NOT NULL,
  postulacion_id       BINARY(16)       NOT NULL,
  registrada_por       BINARY(16)       NULL,        -- usuario de RRHH que la diligenció (sin clave externa: se conserva aunque cambie la cuenta)
  nombres              VARCHAR(200)     NOT NULL,
  fecha_prueba         DATE             NOT NULL,
  telefono             VARCHAR(30)      NOT NULL,
  edad                 TINYINT UNSIGNED NOT NULL,
  categoria_licencia   VARCHAR(3)       NOT NULL,
  vencimiento_licencia DATE             NOT NULL,
  anos_experiencia     TINYINT UNSIGNED NOT NULL,
  empresas             TEXT             NOT NULL,
  vehiculos            TEXT             NOT NULL,
  registrada_en        DATETIME(3)      NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_prueba_conduccion_postulacion (postulacion_id),
  KEY ix_prueba_conduccion_fecha (fecha_prueba),
  CONSTRAINT ck_prueba_conduccion_edad  CHECK (edad BETWEEN 18 AND 99),
  CONSTRAINT ck_prueba_conduccion_anos  CHECK (anos_experiencia <= 60),
  CONSTRAINT fk_prueba_conduccion_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_prueba_conduccion_usuario     FOREIGN KEY (registrada_por) REFERENCES usuarios (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS prueba_conduccion_criterios (
  prueba_id BINARY(16)       NOT NULL,
  criterio  TINYINT UNSIGNED NOT NULL,
  resultado VARCHAR(2)       NOT NULL,              -- 'SI' o 'NO'
  PRIMARY KEY (prueba_id, criterio),
  CONSTRAINT ck_prueba_conduccion_resultado CHECK (resultado IN ('SI', 'NO')),
  CONSTRAINT fk_pcc_prueba   FOREIGN KEY (prueba_id) REFERENCES pruebas_tecnicas_conduccion (id) ON DELETE CASCADE,
  CONSTRAINT fk_pcc_criterio FOREIGN KEY (criterio)  REFERENCES criterios_conduccion (numero)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS prueba_conduccion_estados (
  prueba_id BINARY(16)  NOT NULL,
  estado    VARCHAR(20) NOT NULL,
  PRIMARY KEY (prueba_id, estado),
  CONSTRAINT fk_pce_prueba FOREIGN KEY (prueba_id) REFERENCES pruebas_tecnicas_conduccion (id) ON DELETE CASCADE,
  CONSTRAINT fk_pce_estado FOREIGN KEY (estado)    REFERENCES estados_emocionales (codigo)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (17, '017_pruebas_conduccion', UTC_TIMESTAMP(3));
