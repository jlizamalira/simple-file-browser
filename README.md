# Simple File Browser

Explorador de archivos web pequeño, escrito en Go y sin dependencias externas.

![Captura del explorador de archivos](screenshot.png)

## Requisitos

- Go 1.22 o posterior.

## Uso

Inicia el servidor desde la carpeta del proyecto:

```sh
go run . -root "$HOME/Documents"
```

Abre [http://127.0.0.1:8080](http://127.0.0.1:8080). `-root` indica la carpeta que se puede explorar y `-addr` cambia la dirección de escucha:

```sh
go run . -root ./archivos -addr 127.0.0.1:9000
```

También puedes compilar un ejecutable:

```sh
go build -o simple-file-browser .
./simple-file-browser -root "$HOME/Documents"
```

El servidor escucha solo en la máquina local por defecto. Si configuras una dirección accesible desde la red, cualquier persona que pueda conectarse podrá ver y descargar archivos dentro de la carpeta configurada.
