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

## No se encuentra el workspace

`error: Cerne workspace not found` significa que el directorio actual no está dentro de un
workspace que contenga `knowledge/cerne.json`. Entra en el workspace antes de ejecutar `status`,
`context`, `link` o `workflow setup`. Si aún no tienes uno, la corrección indica cómo obtenerlo:
créalo con `cerne init <project-name>` o restáuralo en esta máquina con
`cerne restore <knowledge-origin> --clone <source-origin>`.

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

## Se rechaza un source local

La ruta usada en `--source` o `link` debe ser la raíz de un repositorio Git existente, no bare y con
working tree. Debe ser independiente de `knowledge` y no puede solaparse con rutas protegidas del
workspace.

```sh
git -C ../aplicacion-existente status
cerne link ../aplicacion-existente --replace
```

Usa `--replace` solo cuando ya esté configurado otro source. Reemplaza la referencia del manifiesto,
no los repositorios.

## El setup del workflow está pendiente o falla

Si `init` informa que falta el ejecutable `specify` u `openspec`, el workspace sí fue creado.
Instala por separado el provider elegido y ejecuta dentro del workspace:

```sh
cerne workflow setup
```

Para `invalid or partial workflow layout`, no repitas el setup indefinidamente. Inspecciona
y corrige el directorio parcial perteneciente al provider y ejecuta `cerne doctor` antes de volver a
intentarlo.

## Un clon de source deja el workspace incompleto

Un fallo después de iniciar el clon puede conservar `knowledge` y su auditoría saneada, dejando el
workspace incompleto. Inspecciona primero el registro:

```text
knowledge/runs/source-clone.json
```

Después, asocia un source local válido o elimina manualmente el workspace incompleto tras confirmar
que no contiene nada necesario. `init` no tiene modo de reanudación.

## El manifiesto usa el formato anterior

Los comandos que informan `manifest uses the previous format` necesitan que el manifiesto se convierta
una vez. Ejecuta esto dentro del workspace y luego revisa y haz commit de `cerne.json` en el repositorio
knowledge:

```sh
cerne migrate
```

`cerne restore` también rechaza un knowledge en ese formato. Conviértelo en un clon temporal, que debe
estar en un directorio llamado `knowledge`, y restaura de nuevo tras el push:

```sh
git clone git@host:org/knowledge.git knowledge
cd knowledge
cerne migrate
git add cerne.json
git commit -m "chore: convert Cerne manifest to format 2"
git push
```

## Falla `restore`

El destino derivado del manifiesto restaurado no puede existir. La autenticación y el acceso remoto
son responsabilidad de Git; comprueba que los orígenes funcionen con tu configuración normal de Git.

Si el manifiesto no declara el origen del source, indica `--clone` o `--source`. Sin una terminal, como en
un script, indica también uno de ellos o `--use-declared-origins`.

Restore no tiene modo de reanudación. Lee la corrección mostrada y el registro privado en
`~/.cerne/audit`, corrige la causa e inténtalo de nuevo. Cerne no reemplaza un destino existente
durante la recuperación.

## El paquete de la skill del agente no está disponible

`error: the embedded official cerne-skills package is unavailable` significa que el paquete
incorporado no pudo materializarse o validarse. Comprueba el acceso al directorio temporal del
sistema y reinstala Cerne antes de repetir `cerne skill install <codex|claude|gemini>`.
