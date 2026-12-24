# Solución de problemas

[English](../en/troubleshooting.md) · [Português (Brasil)](../pt-BR/troubleshooting.md) ·
**Español**

[Primeros pasos](getting-started.md) · [Comandos](commands.md)

Cerne envía los errores y la `correction:` sugerida a stderr. Sigue primero esa corrección. La CLI
no tiene mensajes en español: a continuación se citan en inglés, el idioma predeterminado; en
portugués de Brasil empiezan con `erro:` y `correção:`.

## No se encuentra el comando `cerne` o Git

Si el shell no encuentra `cerne`, añade el directorio `GOBIN` o `GOPATH/bin` de Go a `PATH`.
Confirma la instalación con:

```sh
cerne --version
```

Para `error: Git is unavailable`, instala Git y verifica que `git --version` funcione en el mismo shell.

## `cerne setup` necesita una terminal

El asistente hace preguntas, por lo que se rechaza en scripts, pipes y CI. Usa los comandos listados en el
mensaje, descritos en [paso a paso sin el asistente](getting-started.md#paso-a-paso-sin-el-asistente).

## `cerne setup` dice que cerne no está en `PATH`

El chat llama a `cerne` en cada mensaje, por lo que el triaje lo necesita en `PATH`. Añade la carpeta que muestra
el mensaje al archivo de inicio de tu shell, abre una terminal nueva y ejecuta `cerne setup` de nuevo.

## No se encuentra el workspace

`error: Cerne workspace not found` significa que el directorio actual no está dentro de un
workspace que contenga `knowledge/cerne.json`. Entra en el workspace antes de ejecutar `status`,
`context`, `link` o `workflow setup`. Si aún no tienes uno, la corrección indica cómo obtenerlo:
créalo con `cerne init <project-name>` o restáuralo en esta máquina con
`cerne restore <knowledge-origin>`.

`cerne doctor` es diferente: ejecútalo desde la raíz del workspace.

```sh
cd mi-proyecto
cerne doctor
cerne context
```

Si `knowledge/cerne.json` se eliminó o dañó, restáuralo desde el repositorio knowledge antes de
continuar.

## `init` rechaza el destino

Cerne nunca reemplaza contenido existente. Usa un nombre de proyecto cuyo destino no exista o sea
un directorio normal vacío. Inspecciona el directorio antes de eliminar cualquier cosa.

Una aplicación local existente debe vincularse en lugar de usarse como destino:

```sh
cerne init mi-proyecto --source ../aplicacion-existente
```

## Se rechaza un repositorio local

La ruta usada en `--source` o `link` debe ser la raíz de un repositorio Git existente, no bare y con
working tree. Debe ser independiente de `knowledge` y no puede solaparse con rutas protegidas del
workspace.

```sh
git -C ../aplicacion-existente status
cerne link ../aplicacion-existente
```

Dentro del workspace, la carpeta debe estar en la raíz y llevar el nombre del repositorio. Usa
`--replace` solo cuando ya haya otra carpeta registrada con el mismo nombre. Reemplaza la entrada del
manifiesto, no los repositorios.

## El setup del workflow está pendiente o falla

Si `init` informa que falta el ejecutable `specify` u `openspec`, el workspace sí fue creado.
Instala por separado el provider elegido y ejecuta dentro del workspace:

```sh
cerne workflow setup
```

Para `invalid or partial workflow layout`, no repitas el setup indefinidamente. Inspecciona
y corrige el directorio parcial perteneciente al provider y ejecuta `cerne doctor` antes de volver a
intentarlo.

## Un clon deja el workspace incompleto

Un fallo después de iniciar el clon puede conservar `knowledge` y su auditoría saneada, dejando el
workspace incompleto. Inspecciona primero el registro:

```text
knowledge/runs/source-clone.json
```

Después, vincula un repositorio local válido con `cerne link` o elimina manualmente el workspace incompleto tras confirmar
que no contiene nada necesario. `init` no tiene modo de reanudación.

## Actualizar proyectos de una versión anterior

Instala la versión nueva y ejecuta esto en la raíz de cada proyecto:

```sh
cerne setup
```

Muestra qué está desactualizado y lo actualiza después de que confirmes. Si el manifiesto aún usa un formato antiguo,
`cerne setup` lo avisa y remite a la sección siguiente; no lo convierte.

## El manifiesto usa un formato antiguo

Los comandos que informan `manifest uses a format older than 3` necesitan que `knowledge/cerne.json` se
reescriba a mano, una vez. Cerne 0.23.0 ya no lo convierte. El formato 3 lista cada repositorio de
código en `repositories`, con `version` igual a `3`:

```json
{
  "name": "mi-proyecto",
  "version": 3,
  "repositories": [
    { "name": "api", "origin": "git@host:org/api.git" },
    { "name": "docs", "path": "../../compartido/docs" }
  ]
}
```

- `name` es la carpeta `<raíz>/<nombre>`. Mueve o renombra la carpeta del antiguo `source` para que
  coincida, o déjala donde está y declara `path`.
- `path` solo existe para carpetas fuera de la raíz del workspace.
- `origin` es opcional; `cerne link <carpeta>` lo guarda a partir del remoto `origin`.
- Elimina `primary` y el campo `source` de nivel superior; Cerne rechaza campos desconocidos y nombra el que encontró.

Después ejecuta `cerne doctor`, revisa y haz commit de `cerne.json` en el repositorio knowledge. A partir
de ahí, todos en ese workspace necesitan Cerne 0.23.0 o posterior.

`cerne restore` también rechaza un knowledge en formato antiguo. Reescríbelo en un clon temporal y
restaura de nuevo tras el push.

## Falla `restore`

El destino derivado del manifiesto restaurado no puede existir. La autenticación y el acceso remoto
son responsabilidad de Git; comprueba que los orígenes funcionen con tu configuración normal de Git.

Solo se clonan los repositorios con `origin` y sin `path`; los demás aparecen al final con el comando
`cerne link` que los registra de nuevo. Sin una terminal, como en un script, indica `--use-declared-origins`.

Restore no tiene modo de reanudación. Lee la corrección mostrada y el registro privado en
`~/.cerne/audit`, corrige la causa e inténtalo de nuevo. Cerne no reemplaza un destino existente
durante la recuperación.

## El paquete de la skill del agente no está disponible

`error: the embedded official cerne-skills package is unavailable` significa que el paquete incorporado
no pudo materializarse o validarse. Comprueba el acceso al directorio temporal del sistema y reinstala
Cerne antes de repetir `cerne skill install <codex|claude|antigravity>`.

## La skill de la máquina está desactualizada

`cerne skill install` instala en el workspace, pero Claude Code seguiría usando la copia más antigua de tu carpeta
personal. Actualiza esa copia con el comando que muestra la corrección, o deja que `cerne setup` lo haga:

```sh
cerne skill install claude cerne-context --global
```

Si Cerne no instaló esa copia, actualízala o muévela tú mismo.

## El triaje está instalado en Codex, pero nunca actuó

`cerne triage status` muestra `installed; has not acted yet, approve the hook with /hooks in Codex`. Comprueba
estas causas, en este orden:

- El hook no fue aprobado: abre Codex, ejecuta `/hooks` y aprueba el hook de Cerne.
- El chat se abrió antes de la instalación: abre uno nuevo.
- El chat se abrió fuera del workspace: ábrelo en la raíz del workspace. Un repositorio vinculado desde otro
  directorio con `--source` o `link` está fuera del workspace.

Después, envía un mensaje y ejecuta `cerne triage status` de nuevo.

## Codex rechaza un paso que escribe sin preguntar

Un paso que escribe necesita tu aprobación. Si la sesión de Codex no puede mostrar la petición, el paso se
rechaza. Inicia Codex de modo que pueda preguntar:

```sh
codex -a on-request
```

## Se rechaza un paso

`error: role-unbound`, `error: runtime-unavailable` y `error: runtime-blocked` significan que no se inició
ningún agente. Consulta las elecciones actuales con `cerne runtime list`:

| Código | Causa | Corrección |
| --- | --- | --- |
| `role-unbound` | No se eligió ningún runtime para el rol | Elige uno con `cerne runtime set <rol> <runtime>`, o deja que el chat cumpla el rol |
| `runtime-unavailable` | El comando del agente no está en el `PATH` que ve el chat | Instala el agente, o corrige el `PATH` y vuelve a abrir el chat; también puedes elegir otro |
| `runtime-blocked` | El runtime está bloqueado en este workspace | Permítelo con `cerne runtime unblock <runtime>`, o elige otro |

## Un paso termina con `violation`

Al final, Cerne encontró algo que el paso no puede hacer, como modificar archivos cuando solo lee
o crear un commit. Las ediciones que hiciste durante el paso también pueden causarlo. No se revirtió nada, y la
respuesta del agente aún puede ser útil.

El resultado lista cada caso en `violations` y los archivos en `changes`. Antes de decidir qué conservar, revisa
cada repositorio:

```sh
git -C knowledge status
git -C knowledge diff
git -C mi-app status
git -C mi-app diff
```

Para `commit-created`, usa también `git log`. Para repositorios vinculados desde otro directorio, usa las
rutas que muestra `cerne context`. La verificación no cubre archivos
ignorados por Git ni archivos fuera de los repositorios registrados.

## Se ignoran tus flujos o roles propios

Los flujos y roles del knowledge del workspace solo se usan después de que los aceptas en esta máquina.
Comprueba los archivos y corrige lo que se indique:

```sh
cerne pipeline validate
```

Revisa su contenido, porque se convierte en instrucciones para agentes, y después acéptalos:

```sh
cerne triage accept
```

Un archivo inválido sigue sin poder usarse después de aceptarlo, hasta que lo corrijas.

## Falta `bwrap` o `socat`

No es un error. Claude cumple pasos que escriben en todos los sistemas. En Linux, cuando ambos están en el
`PATH`, Cerne también usa un sandbox que reduce el alcance de los comandos que ejecuta Claude. Si falta
cualquiera de ellos, el paso se ejecuta sin esta protección adicional. Para tenerla, instala ambos con el gestor
de paquetes de tu distribución.
