# Seguridad y autorización

[English](security.md) · [Português (Brasil)](security.pt-BR.md) · [Español](security.es-ES.md)

El endpoint de GopherScope expone el perfil del proceso, y el perfil es información sensible: muestra funciones, rutas y volumen de trabajo. Por eso GopherScope nace cerrado y exige que el servicio diga quién puede entrar (PRJ-07 §2, ADR-0011).

## Cerrado por defecto

Sin autorizador, y sin `WithInsecureNoAuth`, toda ruta responde `403` con el error `unauthorized` y el mensaje fijo `not authorized`. El motivo del rechazo va al log, en el registro `gopherscope.denied`, y nunca a la respuesta. La comprobación se ejecuta antes del enrutamiento y antes de leer el cuerpo, así que una solicitud rechazada no llega a ninguna ruta.

```bash
curl -i http://127.0.0.1:8080/debug/gopherscope/    # 403 sem o autorizador configurado
```

## Escribir el autorizador

`Authorizer` es `func(*http.Request) error`. Devolver `nil` deja pasar la solicitud; devolver un error la rechaza, y el error va solo al log. El servicio usa lo que ya tiene para decidir: sesión, token, mTLS o red interna. La biblioteca no implementa inicio de sesión (PRJ-07 §2.2).

Para registrar quién inició la sesión en el log de auditoría, se llama a `gopherscope.WithActor(r.Context(), nombre)` dentro del autorizador. El nombre llega al log aunque el autorizador descarte el contexto devuelto (RFC-0012 §8).

El autorizador del ejemplo `examples/nethttp` compara el token en tiempo constante y, sin token configurado, deja pasar solo el origen `127.0.0.1`. Ese comportamiento es del ejemplo, no de la biblioteca: la biblioteca no tiene excepción para loopback.

```go
func authorizer(token string) gopherscope.Authorizer {
	return func(r *http.Request) error {
		if token != "" {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 { // constant time: the token is a secret
				return errors.New("missing or wrong bearer token")
			}
			return nil
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host != "127.0.0.1" {
			return errors.New("not from 127.0.0.1 and no token set")
		}
		return nil
	}
}
```

Recomendación: servir GopherScope en un puerto o en una ruta administrativa separada, detrás de una red interna o de un proxy con autenticación, y no junto al tráfico público de la aplicación.

## Modo sin autorización

`WithInsecureNoAuth()` deja pasar toda solicitud, sin actor. Existe para ejecución local y para pruebas. Al crear el `Scope`, la biblioteca registra una advertencia `gopherscope.insecure`, y la opción no puede combinarse con `WithAuthorizer` (`options.go`). No debe usarse en producción.

## Límites de uso

Los valores predeterminados están en `DefaultLimits()` (PRJ-09 §3):

| Límite | Predeterminado | Campo de `Limits` |
|---|---|---|
| intervalo mínimo entre el fin de una sesión y el inicio de la siguiente | 60 s | `MinInterval` |
| ventana máxima de una receta de CPU | 120 s | `MaxCPUWindow` |
| ventana máxima de una receta con trace | 30 s | `MaxTraceWindow` |
| sesiones guardadas en memoria | 5 | `MaxSessions` |
| memoria total de las sesiones guardadas | 64 MiB | `MaxStoreBytes` |

Una sola sesión se ejecuta a la vez: la segunda devuelve `409 busy`, y una sesión iniciada antes del intervalo mínimo devuelve `429 rate_limited` con `Retry-After`. Se configura con `WithLimits(Limits{...})`: un campo en cero mantiene el predeterminado, y un campo negativo es un error. El tamaño máximo de un perfil leído por el análisis es 64 MiB y cambia con `WithMaxProfileBytes`; un perfil mayor se omite con una advertencia.

## Enmascaramiento de etiquetas

Las etiquetas de pprof (por ejemplo, `user` o `tenant`) pueden contener datos personales o de clientes. El informe muestra la clave y el valor, con el valor reemplazado por `***` cuando la clave contiene una de las palabras sensibles, sin distinguir mayúsculas. Las palabras predeterminadas son `analysis.DefaultMaskedKeys`: `user`, `email`, `token`, `tenant` y `authorization`. Para cambiar la lista se usa `WithMaskedLabels(...)`; una palabra vacía es un error.

## Lo que el informe nunca incluye

Según PRJ-07 §3 y §2.4:

- argumentos y variables de entorno del proceso;
- argumentos de función del volcado de goroutines (el volcado en bruto solo sale por la descarga del perfil, que exige la misma autorización);
- la ruta absoluta de la máquina de compilación: el prefijo del módulo se mantiene, y el directorio local se recorta (RFC-0003 §5 R5).

La versión de Go y las dependencias aparecen en el informe y pueden desactivarse.

## Encabezados y página

La página y la API responden con `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` y una `Content-Security-Policy` restrictiva, con `default-src 'none'` (ADR-0009). La página no carga script, estilo, fuente ni imagen desde fuera del proceso.

## Proxy inverso

`WithTrustProxy()` hace que la API lea `X-Forwarded-Prefix` para armar los enlaces. Activar la opción solo detrás de un proxy que defina el encabezado (véase [`integration.es-ES.md`](integration.es-ES.md#prefijo-de-montaje-y-proxy-inverso)).

## Idioma

El texto legible sale en `pt-BR` por defecto; `WithLang` acepta `en-US` y `es-ES` (RFC-0015 §4.1).
