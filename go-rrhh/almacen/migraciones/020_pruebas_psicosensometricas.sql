-- 020_pruebas_psicosensometricas.sql
-- Registro de la prueba psicosensométrica de cada persona citada en SIMA (sima.agxproducts.com).
--
--   pruebas_psicosensometricas   un registro por postulación: la clave única evita registrarla dos veces en SIMA.
--                                fecha_prueba es el día de la cita de la persona (ese día presenta la prueba).
--                                estado 'completado' = SIMA creó el evaluado; 'error' = no se pudo y se puede reintentar.
--                                captura es el formulario de SIMA ya lleno, tomada ANTES de pulsar Save.
--
-- La cédula no se guarda aquí: sale de la persona (personas.cedula_cifrada) y del formulario de selección.
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS pruebas_psicosensometricas (
  id             BINARY(16)   NOT NULL,
  postulacion_id BINARY(16)   NOT NULL,
  registrada_por BINARY(16)   NULL,          -- usuario de RRHH que pulsó "Realizar proceso"
  fecha_prueba   DATE         NOT NULL,
  estado         VARCHAR(12)  NOT NULL,
  mensaje        VARCHAR(500) NOT NULL,      -- lo que respondió SIMA (o el motivo del error)
  url_sima       VARCHAR(500) NULL,          -- página a la que llevó SIMA tras guardar
  captura        MEDIUMBLOB   NULL,          -- JPEG del formulario lleno
  registrada_en  DATETIME(3)  NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_psicosensometrica_postulacion (postulacion_id),
  KEY ix_psicosensometrica_fecha (fecha_prueba),
  CONSTRAINT ck_psicosensometrica_estado CHECK (estado IN ('completado', 'error')),
  CONSTRAINT fk_psicosensometrica_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_psicosensometrica_usuario     FOREIGN KEY (registrada_por) REFERENCES usuarios (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (20, '020_pruebas_psicosensometricas', UTC_TIMESTAMP(3));
