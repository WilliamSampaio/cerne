# Primeros pasos con Cerne

[English](../en/getting-started.md) · [Português (Brasil)](../pt-BR/getting-started.md) ·
**Español**

Para Cerne v0.19.0 (manifiesto v2). [Sugiere una corrección](https://github.com/WilliamSampaio/cerne/issues/new).

Cerne mantiene las especificaciones, decisiones e instrucciones de IA de un proyecto separadas de su
código fuente, para que los agentes trabajen con el mismo contexto sin contaminar lo que entregas.

Administra un espacio de trabajo de software con dos repositorios Git independientes:

- `knowledge` guarda contexto del producto, decisiones, políticas y registros de ejecución.
  Normalmente es privado.
- `source` guarda el código fuente de la aplicación.

La raíz del espacio de trabajo conecta estos repositorios, pero no es un repositorio Git. Cerne no
hace commit, push, publicación ni despliegue de tu trabajo.

## Antes de comenzar

Necesitas Git en `PATH` y Linux, macOS o Windows (con Go en Windows).

En Linux y macOS, instala el binario standalone estable más reciente sin Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

El instalador escribe solo `~/.local/bin/cerne`, nunca usa `sudo` y nunca edita archivos de perfil
del shell. Si `~/.local/bin` no está en `PATH`, añádelo manualmente. Para versiones fijas,
instalación manual o eliminar Cerne, consulta [Instalación](../../README.es.md#instalación).

Para instalar Cerne con Go (necesario en Windows):

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
```

Go instala el binario en `GOBIN`, o en `GOPATH/bin` cuando `GOBIN` no está definido. Añade ese
directorio a `PATH` si no se encuentra el comando `cerne`.

## Crea tu espacio de trabajo

Elige el comando que represente dónde está ahora tu código fuente:

| Punto de partida | Comando | Qué sucede |
| --- | --- | --- |
| Proyecto nuevo | `cerne init mi-proyecto` | Crea repositorios `knowledge` y `source` vacíos. |
| Repositorio local existente | `cerne init mi-proyecto --source ../mi-app` | Vincula el repositorio sin moverlo ni modificarlo. |
| Repositorio remoto existente | `cerne init mi-proyecto --clone git@host:org/mi-app.git` | Clona el repositorio en el espacio de trabajo como `source`. |

Entra en el espacio de trabajo y comprueba su estructura:

```sh
cd mi-proyecto
cerne doctor
cerne status
cerne context
```

`doctor` valida la estructura y los límites de seguridad. `status` resume el estado local de Git en
ambos repositorios y termina con el próximo comando sugerido. `context` muestra las rutas y el
workflow opcional detectado por Cerne. Estos comandos son de solo lectura. Los mensajes de la CLI
están en inglés por defecto; consulta [Idioma](../../README.es.md#idioma) para cambiar a portugués de
Brasil.

## Entiende la estructura

```text
mi-proyecto/
├── knowledge/
│   ├── .git/
│   ├── cerne.json
│   ├── README.md
│   ├── product/
│   ├── specs/
│   ├── decisions/
│   ├── policies/
│   └── runs/
└── source/
    └── .git/
```

Empieza por `knowledge/README.md`; usa el idioma efectivo `en` o `pt-BR` y explica las colecciones,
los límites entre los repositorios y los comandos seguros sin depender de un workflow o agente.

Trabaja con `knowledge` y `source` como repositorios separados: cada uno tiene su propio historial,
ramas, commits y remotos. No guardes credenciales ni secretos en ninguno de ellos.

## Workflow opcional

Puedes preparar un workflow de especificación compatible al crear el espacio de trabajo:

```sh
cerne init mi-proyecto --workflow speckit
cerne init mi-proyecto --workflow openspec
```

Cerne usa una instalación local existente de `specify` u `openspec`; nunca instala ni actualiza
estas herramientas. Si el ejecutable no está disponible durante la creación, instálalo por separado
y después ejecuta:

```sh
cerne workflow setup
```

Para instalar también las skills opcionales de Cerne para un agente (aquí para Codex; `claude` y
`antigravity` son las otras opciones), ejecuta:

```sh
cerne skill install codex
```

`codex` y `claude` instalan todas las skills oficiales compatibles; `antigravity` instala la skill de
flujo Git. Todos reciben también las skills de terceros
[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) y
[`ponytail`](https://github.com/DietrichGebert/ponytail), descargadas en versiones fijadas. `ponytail`
cambia cómo el agente escribe código en todos tus proyectos, no solo en workspaces de Cerne; di `"stop
ponytail"` para desactivarla en una conversación, o borra su carpeta para quitarla (instalar el
portafolio de nuevo la trae de vuelta). Consulta [`cerne skill
install`](commands.md#cerne-skill-install-codexclaudeantigravity-cerne-contextcerne-product-discoverycerne-git-workflowrepo-polishponytail)
para más detalles.

## Restaura un espacio de trabajo existente

Si el manifiesto [declara los orígenes](commands.md#cerne-origin-setunset-nombre) de los repositorios de
código, basta con el origen de `knowledge`. Cerne muestra lo que va a clonar y pide confirmación:

```sh
cerne restore git@host:org/knowledge.git
```

Para declararlos antes, ejecuta `cerne origin set source` en el workspace y haz commit y push del
repositorio knowledge. Sin origen declarado, indica un origen o una ruta local para `source`:

```sh
cerne restore git@host:org/knowledge.git --clone git@host:org/source.git
cerne restore ../knowledge.git --source ../source-existente
```

Cerne crea un destino nuevo y se niega a reemplazar uno existente.

## Delega tu primera solicitud

Desde Claude Code o Codex, Cerne puede clasificar lo que pides y entregar cada paso del trabajo al agente
que elegiste. Es opcional. Necesitas:

- `cerne` en el `PATH`: `cerne --version` debe funcionar sin la ruta completa;
- la herramienta en la que conversas, Claude Code o Codex, y el agente que hará el trabajo, ambos
  instalados y con la sesión iniciada;
- un [workspace](#crea-tu-espacio-de-trabajo) cuyo `source` ya tenga el código que hay que corregir.

**Antes de empezar:** la tarea y los archivos que lee un agente pueden enviarse al proveedor de ese agente.
Cerne nunca hace commit ni push; revisar el resultado y hacer el commit te corresponde a ti.

Ejecuta los comandos en la raíz del workspace:

1. Instala el triaje en la herramienta en la que conversas. Para Codex, usa `codex` en lugar de `claude`:

   ```sh
   cerne triage install claude
   ```

2. Solo en Codex, ábrelo, ejecuta `/hooks` y aprueba el hook de Cerne. Hasta entonces, Codex lo ignora.

3. Elige quién implementa y compruébalo:

   ```sh
   cerne runtime set implementer codex
   cerne runtime list
   ```

   El agente debe aparecer como `available`. Esto indica que se encontró su comando, no que hayas
   iniciado sesión. Un rol sin runtime lo cumple el propio chat. También puedes elegir `claude` y
   `antigravity`; Antigravity ejecuta `agy` (instálalo e inicia sesión primero). Añade `--model` para
   elegir el modelo (`cerne runtime models` muestra los nombres) y `--effort` para elegir el nivel de
   esfuerzo.

4. Abre un chat nuevo en la raíz del workspace y pide una corrección con palabras sencillas, por ejemplo:
   "El descuento se aplica dos veces. Corrígelo". El chat dice qué flujo eligió y pide tu aprobación antes
   de delegar un paso que escribe.

5. Comprueba cuándo actuó el triaje por última vez en cada chat y quién cumple cada rol:

   ```sh
   cerne triage status
   ```

6. Para detenerlo, desactiva el triaje en este workspace o elimínalo del chat con `claude` o `codex`:

   ```sh
   cerne triage off
   cerne triage uninstall claude
   ```

En Linux, instalar `bwrap` y `socat` añade un sandbox cuando Claude escribe. Esta protección adicional es
opcional.

Para elegir otros roles y modelos o crear flujos propios, consulta
[`cerne triage`](commands.md#cerne-triage-install-claudecodexuninstall-claudecodexonoffacceptstatus) y los
comandos siguientes. Si algo no funciona, consulta la
[solución de problemas](troubleshooting.md#el-triaje-está-instalado-en-codex-pero-nunca-actuó).

## Detalles de los comandos

Consulta la [referencia de comandos](commands.md), los
[códigos de salida](../../README.es.md#códigos-de-salida-y-streams) y las reglas de
[seguridad y privacidad](../../README.es.md#seguridad-y-privacidad). Para obtener instrucciones de
recuperación, consulta la [solución de problemas](troubleshooting.md).
