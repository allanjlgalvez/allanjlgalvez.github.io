# NEXUS — contexto para Claude Code

NEXUS es la base de datos personal de contactos de Allan: familia y amigos,
datos médicos, vehículos que manejan, mascotas, fotos, documentos, notas y
relaciones mostradas como diagrama. Es **100 % local y portable**: un solo
`nexus.exe` más la carpeta `datos/` junto a él. Allan usa **Windows**, lo tiene
en **`D:\Nexus`** y lo consulta desde el celular en su Wi-Fi de casa.

Toda la interfaz, los textos y los mensajes de commit van **en español**.

## Reglas importantes

- **Los datos reales viven en `D:\Nexus\datos\`. Nunca los borres, muevas ni
  modifiques en pruebas, y nunca los subas a git.** Para probar usa otra
  carpeta: `-datos D:\Nexus\pruebas`.
- El repositorio (`allanjlgalvez/allanjlgalvez.github.io`) es **público** y es
  su sitio de GitHub Pages. NEXUS vive en la rama **`ccr-04ee6d84-hyehhm`**,
  carpeta `nexus/`. **No la unas a `main`**: se publicaría en su sitio.
- Nada de datos personales, contraseñas ni rutas privadas en commits.
- Sin dependencias pesadas: Go puro (sin CGO) y JavaScript sin frameworks ni
  paso de compilación. La interfaz va incrustada en el `.exe` con `go:embed`,
  así que **cualquier cambio en `web/` requiere recompilar**.

## Estructura

```
D:\Nexus\
├── nexus.exe            ← programa en uso (lo instala/actualiza actualizar.bat)
├── actualizar.bat       ← compila la última versión en la PC (o la descarga si no hay Go/Git)
├── datos\               ← DATOS REALES: nexus.db, archivos\, respaldos\, config.json
└── codigo\              ← este repositorio (rama ccr-04ee6d84-hyehhm)
    ├── .github\workflows\nexus.yml   ← compila y publica nexus.exe en cada push
    └── nexus\
        ├── main.go        arranque, config.json, IPs de la red local, abrir navegador
        ├── db.go          esquema SQLite + migraciones (PRAGMA user_version) + tipos iniciales
        ├── api.go         rutas REST, cabeceras de seguridad, archivos
        ├── auth.go        contraseña bcrypt, sesiones en BD (cookie nexus_s), límite de intentos
        ├── backup.go      respaldo .nexus (scrypt + AES-256-GCM por bloques) y -restaurar
        ├── importer.go    descarga de fotos de Google (solo *.googleusercontent.com / *.ggpht.com)
        ├── cleaner.go     depurador: papelera, verificar, fusionar duplicados, exportar CSV de Google y JSON
        ├── circles.go     círculos: lista cerrada, renombrar, fusionar, asignar en grupo
        ├── console_windows.go  consola UTF-8 y título en Windows
        ├── web\index.html, app.css, app.js, circles.js, import.js, cleaner.js, vendor\ (cytoscape 3.35, fuentes Rajdhani/Orbitron)
        ├── actualizar.bat (CRLF, sin acentos; crea el acceso directo del escritorio), build.sh, LEEME.md (manual para Allan)
        ├── assets\icon.svg  icono maestro; winres\ (PNGs + winres.json) → rsrc_windows_amd64.syso (icono y versión del .exe)
        ├── web\icons\ + web\manifest.webmanifest  iconos para «Agregar a pantalla de inicio»
        └── dev\seed.py    carga datos ficticios de prueba
```

## Arquitectura

- **Modelo genérico y configurable** (así Allan puede agregar campos sin código):
  - `types`: tipos de registro (Persona, Vehículo, Mascota…) con `color`, `icon`,
    `shape` (forma del nodo en Cytoscape) y `schema` JSON:
    `{"sections":[{"id","label","fields":[{"key","label","type","options"}]}]}`.
    Tipos de campo: text, textarea, number, date, select, phone, email, url, checkbox.
  - `entities`: `name`, `photo_id`, `tags` (JSON array), `data` (JSON objeto `key → valor`),
    `deleted_at` (≠ '' = en la papelera) y `verified` (fecha en que se revisó en el triage).
    **Nada se borra de inmediato**: `DELETE /api/entities/:id` manda a la papelera; solo
    `POST /api/trash/purge` borra definitivamente. Todas las consultas de la app deben
    filtrar `deleted_at=''` (usar la constante `entityCols` + `scanEntity`).
  - `relations` (dirigidas: `from_id —label→ to_id`), `events` (notas: `kind` = nombre de la
    categoría, `date` opcional; categorías en `settings.note_categories` como `[{name,color}]`,
    se editan con `PUT /api/note-categories` y `GET /api/all` las trae con su conteo),
    `files` (en `datos/archivos/<entity_id>/`, miniatura opcional `_t.jpg`),
    `settings` (hash de contraseña), `sessions`.
  - Las claves de campo son inmutables; si se quita un campo, sus datos se
    muestran en la pestaña «Otros datos». Claves usadas por la interfaz:
    `fecha_nacimiento` (cumpleaños), `telefono`, `telefono_2`, `email`,
    `direccion`, `empresa`, `ocupacion`, `apodo`, `alergias`/`tipo_sangre` (resaltados).
    La sección `medico` se llama «Emergencia» y solo tiene `tipo_sangre`, `alergias` y
    `contacto_emergencia`; lo demás de salud va en notas «Salud» (migración v3, `notes.go`).
  - `circles` (`id`, `name`, `color`, `sort`) + `entity_circles` (muchos a muchos, ON DELETE
    CASCADE), migración v4 con Familia/Amigos/Trabajo/Juegos. Son una **lista cerrada**: no puede
    haber dos con el mismo `circleKey` (minúsculas, sin acentos ni «s»/«es» final; la versión de
    `circles.go` y la de `web/circles.js` deben coincidir). `GET /api/all` trae `circles` con su
    conteo y cada entidad trae `circles: [ids]`. `PUT /api/entities/:id` solo cambia los círculos
    si el cuerpo trae `circles`. Rutas: `POST|PUT|DELETE /api/circles[/:id]`,
    `POST /api/circles/:id/merge {into}`, `POST /api/circles/:id/members {ids, remove}`.
    Al fusionar contactos (`hMerge`) los círculos del duplicado pasan al que se conserva.
    Las etiquetas (`tags`) siguen existiendo aparte; casi todas vienen de importaciones.
- **Cambios de esquema**: agregar una cadena nueva al final de `migrations` en
  `db.go`; nunca editar las existentes. Si hace falta código Go, registrarlo en
  `migrationSteps`. Antes de migrar una base con datos se guarda
  `respaldos/auto/antes-de-actualizar-v<N>-<fecha>.db`.
- **API**: `GET /api/all` devuelve tipos + entidades + relaciones; el navegador
  guarda todo en memoria (`S`) y busca del lado del cliente. Toda petición que no
  sea GET debe traer la cabecera `X-Nexus: 1` (protección CSRF) y la cookie de
  sesión. Los archivos se sirven con `Content-Security-Policy: sandbox`.
- **Frontend** (`app.js`): `h(tag, props, ...hijos)` crea el DOM (los hijos se
  agregan antes que las props, para que `value` de `<select>` funcione); `ic(nombre)`
  da íconos SVG; `api()`, `modal()`, `confirmDlg()`, `toast()`; router por hash:
  `#/red`, `#/lista`, `#/e/:id`, `#/e/:id/editar`, `#/ajustes`, `#/tipo/:id|nuevo`.
  `import.js` contiene el importador vCard/CSV, `circles.js` los círculos (filtros, selector,
  selección múltiple en la Lista, panel de Sistema) y `cleaner.js` el Depurador (`#/depurador/<pestaña>`);
  ambos usan las funciones globales de `app.js`. Una vista que agrega atajos de teclado debe
  quitarlos en `S.leave` (lo llama `route()` al cambiar de pantalla).
- **Depurador**: el análisis (duplicados por teléfono normalizado a 10 dígitos, correo y nombres
  parecidos; incompletos; empresas por palabras clave y correo corporativo) corre en el navegador.
  La fusión (`POST /api/merge`) es en el servidor, en una transacción: llena vacíos, mueve
  conexiones/eventos/archivos, guarda conflictos como nota y manda los duplicados a la papelera.
  Los pares marcados «No son duplicados» se guardan en `localStorage` (`nx.notdup`).
- **Diagramas (Cytoscape)**: crear siempre con `makeCy()` y `runLayout()`; al
  cambiar de pantalla `destroyCys()` detiene animaciones antes de destruir
  (si no, aparece `Cannot read properties of null (reading 'notify')`). El
  layout `cose` usa `animate: 'end'` por esa misma razón. Los íconos SVG en data
  URI necesitan `width`/`height` o se ven cortados en el lienzo.
- **Estilo**: oscuro, HUD cyberpunk; cian `#00f0ff`, magenta `#ff2a6d`, amarillo
  `#fcee0a`, naranja `#f99e1a`; esquinas recortadas (`.cut`), botones en
  paralelogramo (`.btn`), títulos en Orbitron, texto en Rajdhani. Debe verse bien
  en celular (navegación inferior bajo 860 px).

## Comandos (Windows)

Requisitos: `winget install GoLang.Go Git.Git` (Go 1.26+, lo pide `go.mod`).
Opcional para pruebas: Python 3 con Pillow, y Node con Playwright.

```bat
cd D:\Nexus\codigo\nexus
go vet ./...
go build -o D:\Nexus\pruebas\nexus.exe .

rem Probar SIN tocar los datos reales (otro puerto para no chocar con el NEXUS abierto):
mkdir D:\Nexus\pruebas\datos
echo {"puerto":8790,"red_local":false,"abrir_navegador":true}> D:\Nexus\pruebas\datos\config.json
D:\Nexus\pruebas\nexus.exe -datos D:\Nexus\pruebas\datos

rem Cargar datos ficticios (contraseña de prueba: prueba123) en una base VACÍA:
set NEXUS_URL=http://localhost:8790
python dev\seed.py
```

Para que Allan use la versión nueva: cerrar NEXUS y copiar el `.exe` compilado
a `D:\Nexus\nexus.exe` (o hacer push y que él corra `actualizar.bat`).

## Icono

Si cambia `assets/icon.svg`: volver a generar los PNG (`winres/icon-*.png`,
`web/icons/*`, `web/favicon.svg`) y luego
`go run github.com/tc-hib/go-winres@latest make --in winres/winres.json --arch amd64`
para regenerar `rsrc_windows_amd64.syso` (se compila solo en Windows/amd64).

## Flujo de publicación

1. Commit en español y `git push origin ccr-04ee6d84-hyehhm`.
2. El workflow `.github/workflows/nexus.yml` compila `nexus.exe` (versión
   `1.1.<run>`, vía `-ldflags -X main.version`) y lo sube a la versión de GitHub
   `nexus-latest` junto con `LEEME.md`, `actualizar.bat` y `version.txt`.
3. Allan da doble clic en `D:\Nexus\actualizar.bat`. Su Windows 11 tiene **Control inteligente
   de aplicaciones** (Smart App Control) activo: decide por archivo, con un modelo de reputación,
   si deja correr un `.exe` sin firma. Algunas compilaciones pasan y otras no (da igual si se
   descargan o se compilan en la PC). El actualizador prueba `nexus.nuevo.exe -h` y, si Windows
   lo bloquea, conserva el `nexus.exe` actual. La solución de fondo es firmar el `.exe`. El
   actualizador hace `git fetch` de la rama (en `D:\Nexus\codigo` si existe, si no en
   `D:\Nexus\.fuente`), extrae `nexus/` con `git archive FETCH_HEAD` a una carpeta temporal
   (no toca el árbol de trabajo) y compila con Go; la versión la toma de `version.txt` del
   release. Solo si no hay Go/Git o falla la compilación, descarga el `.exe` del release.

## Estado actual (v1.2)

Hecho: red (vistas Red/Árbol/Órbita, filtros por tipo, cumpleaños próximos),
expedientes con pestañas por sección, mapa de conexiones navegable, edición,
etiquetas, círculos, notas por categoría, archivos con galería y foto de perfil, búsqueda
global (Ctrl+K, incluye notas), editor de tipos y campos, acceso desde el
celular con QR, cambio de contraseña, respaldo cifrado + restaurar arrastrando
el `.nexus` sobre el `.exe`, respaldo automático diario, importador de Google
Contactos / iPhone / Outlook con detección de duplicados, actualizador, Depurador de
contactos (duplicados, incompletos, empresas, triage rápido, papelera, exportar CSV/JSON).

Ideas pendientes que se platicaron o que convienen:
- Opción de emergencia para restablecer la contraseña desde la PC (sin perder datos).
- Recordatorios (cumpleaños, vigencia de seguros, citas médicas).
- Mover el proyecto a un repositorio privado (habría que cambiar cómo descarga `actualizar.bat`).
- La base no está cifrada en disco; se recomienda BitLocker/VeraCrypt.
