-- 021_consentimientos_informados.sql
-- Formato de consentimiento informado que firma la persona para que SAO6 valide la información del proceso de selección.
--
--   consentimientos_informados   uno por persona: la clave única de la cédula hace que firmarlo dos veces (doble clic,
--                                reintento) no guarde nada extra; la segunda vez devuelve el primero.
--   usuario_id                   la cuenta con la que se firmó (sin clave externa: se conserva aunque la cuenta cambie)
--   postulacion_id               la postulación de la cuenta de candidato, si la tiene
--   cedula_hmac / cedula_cifrada la cédula pseudonimizada (para buscarla) y cifrada, como en formularios_seleccion
--   proposito                    'ingreso' (estudio de ingreso laboral) u 'otro' (con proposito_otro)
--   firma                        PNG de la firma digital
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS consentimientos_informados (
  id             BINARY(16)     NOT NULL,
  usuario_id     BINARY(16)     NOT NULL,
  postulacion_id BINARY(16)     NULL,
  lugar          VARCHAR(60)    NOT NULL,
  fecha          DATE           NOT NULL,
  nombre         VARCHAR(200)   NOT NULL,
  cedula_hmac    CHAR(64)       NOT NULL,
  cedula_cifrada VARBINARY(256) NOT NULL,
  proposito      VARCHAR(10)    NOT NULL,
  proposito_otro VARCHAR(120)   NULL,
  firma          MEDIUMBLOB     NOT NULL,
  firmado_en     DATETIME(3)    NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_consentimiento_cedula (cedula_hmac),
  KEY ix_consentimiento_usuario (usuario_id),
  KEY ix_consentimiento_postulacion (postulacion_id),
  CONSTRAINT ck_consentimiento_proposito CHECK (proposito IN ('ingreso', 'otro')),
  CONSTRAINT fk_consentimiento_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (21, '021_consentimientos_informados', UTC_TIMESTAMP(3));
