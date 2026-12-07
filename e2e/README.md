# End-to-end tests

These tests talk HTTP to a running eric-rest with the real ERiC, and `TestSend` sends a test case (with
`Testmerker`) to ELSTER's servers. Nothing here sends a real return: the one data set without a `Testmerker` goes
to `/data-sets/send` without `live`, which the service refuses before ERiC sees it.

```bash
ERIC_E2E_MANUFACTURER_ID=12345 e2e/run.sh -v
```

`run.sh` builds the image, exports ERiC's test certificate into `testdata/` (never committed), starts the image with
the manufacturer ID and runs `go test -tags e2e ./e2e`. Against an instance that is already running:

| Variable                   | Meaning                                                                    |
|----------------------------|----------------------------------------------------------------------------|
| `ERIC_E2E_URL`             | where eric-rest listens, default `http://localhost:8080`                   |
| `ERIC_E2E_MANUFACTURER_ID` | the manufacturer ID the instance runs with; the data set tests need it     |
| `ERIC_E2E_TOKEN`           | a bearer token, when the instance requires one                             |

The instance needs the `small-business` package or a larger one.

`TestSend` passes only once ELSTER accepts the manufacturer ID for sending. Until then the server answers
`601015001` ("HerstellerID ist nicht zugelassen"); ERiC's sample ID `74931` is refused by ERiC itself with
`610301202`.
