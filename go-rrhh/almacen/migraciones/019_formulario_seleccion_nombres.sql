-- 019_formulario_seleccion_nombres.sql
-- El departamento y la ciudad del formulario de selección se guardan con su NOMBRE (como viene en DIVIPOLA),
-- no con el código. El código solo se usa al validar contra el catálogo (lo hace el servidor).
--
--   1. Se quitan las claves foráneas de esas seis columnas.
--   2. Las columnas pasan a texto para guardar el nombre.
--   3. Los códigos que ya estuvieran guardados se cambian por sus nombres.
--
-- ATENCIÓN: el paso 1 (DROP FOREIGN KEY) no admite IF EXISTS en MariaDB. Ejecutar este archivo UNA sola vez.
-- Si ya se ejecutó y sale error "Can't DROP ... check that it exists", no pasa nada: la migración ya quedó aplicada.

ALTER TABLE formularios_seleccion
  DROP FOREIGN KEY fk_formulario_dep_exp,
  DROP FOREIGN KEY fk_formulario_ciu_exp,
  DROP FOREIGN KEY fk_formulario_dep_nac,
  DROP FOREIGN KEY fk_formulario_ciu_nac,
  DROP FOREIGN KEY fk_formulario_dep_res,
  DROP FOREIGN KEY fk_formulario_ciu_res;

ALTER TABLE formularios_seleccion
  MODIFY departamento_expedicion VARCHAR(80)  NOT NULL,
  MODIFY ciudad_expedicion       VARCHAR(120) NOT NULL,
  MODIFY departamento_nacimiento VARCHAR(80)  NOT NULL,
  MODIFY ciudad_nacimiento       VARCHAR(120) NOT NULL,
  MODIFY departamento_residencia VARCHAR(80)  NOT NULL,
  MODIFY ciudad_residencia       VARCHAR(120) NOT NULL;

UPDATE formularios_seleccion f JOIN departamentos d ON d.codigo = f.departamento_expedicion SET f.departamento_expedicion = d.nombre;
UPDATE formularios_seleccion f JOIN municipios m    ON m.codigo = f.ciudad_expedicion       SET f.ciudad_expedicion       = m.nombre;
UPDATE formularios_seleccion f JOIN departamentos d ON d.codigo = f.departamento_nacimiento SET f.departamento_nacimiento = d.nombre;
UPDATE formularios_seleccion f JOIN municipios m    ON m.codigo = f.ciudad_nacimiento       SET f.ciudad_nacimiento       = m.nombre;
UPDATE formularios_seleccion f JOIN departamentos d ON d.codigo = f.departamento_residencia SET f.departamento_residencia = d.nombre;
UPDATE formularios_seleccion f JOIN municipios m    ON m.codigo = f.ciudad_residencia       SET f.ciudad_residencia       = m.nombre;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (19, '019_formulario_seleccion_nombres', UTC_TIMESTAMP(3));
