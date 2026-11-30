-- 016_pruebas_conocimiento.sql
-- Respuestas de la prueba de conocimiento que envía el candidato desde su cuenta (015).
--
--   usuarios.postulacion_id     la postulación de la cuenta de candidato (la de su última confirmación de asistencia)
--   pruebas_conocimiento        una prueba por postulación: la clave única hace que enviarla dos veces (doble clic,
--                               conexión lenta, reintento) no guarde nada extra; la segunda vez devuelve la misma fecha
--   nombre, fecha_inicio, hora_inicio  lo que la persona vio en los datos de la prueba al entrar
--   respuestas                  JSON {"1":"A", ... "10":"D"} con la letra elegida por pregunta
--   usuario_id                  la cuenta que la envió (sin clave externa: la prueba se conserva aunque la cuenta cambie)
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

ALTER TABLE usuarios
  ADD COLUMN IF NOT EXISTS postulacion_id BINARY(16) NULL AFTER rol;

CREATE TABLE IF NOT EXISTS pruebas_conocimiento (
  id             BINARY(16)   NOT NULL,
  postulacion_id BINARY(16)   NOT NULL,
  usuario_id     BINARY(16)   NOT NULL,
  nombre         VARCHAR(200) NOT NULL,
  fecha_inicio   DATE         NOT NULL,
  hora_inicio    TIME         NOT NULL,
  respuestas     JSON         NOT NULL,
  enviada_en     DATETIME(3)  NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_prueba_postulacion (postulacion_id),
  CONSTRAINT fk_prueba_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (16, '016_pruebas_conocimiento', UTC_TIMESTAMP(3));
