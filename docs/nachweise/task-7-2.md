# TASK-7.2 — FR-Abdeckungsaudit

- **Rolle:** governance
- **Datum:** 2026-12-21
- **Umfang:** FR-001…FR-008 sowie NFR-001/NFR-002 aus [SPECS.md](../SPECS.md)
- **Geprüfte Quellen:** `internal/calc/calc.go`,
  `internal/calc/calc_test.go`, `internal/soap/soap.go`,
  `internal/api/api.go`, `internal/backend/handler.go` sowie die
  zugehörigen Testdateien `internal/soap/soap_test.go`,
  `internal/api/api_test.go`, `internal/backend/handler_test.go`,
  `internal/frontend/frontend_test.go`
- **Status:** Auditergebnis, keine Codeänderung, kein Commit

## 1. Abdeckungstabelle FR-001…FR-008

| FR | Kurztext | Umsetzung (Datei:Zeile/Funktion) | Test (Datei/Testname) | Status | Lücke/Folge |
|----|----------|---------------------------------|-----------------------|--------|-------------|
| FR-001 | Genau eine binäre Expression mit zwei Operanden und einem Operator aus `+ - * /` | `internal/calc/calc.go:22` `Evaluate` (Operator-Weiche `:23-27`, Berechnung `:50-58`) | `internal/calc/calc_test.go:12` `TestEvaluate` (`addition`, `multiplication`, `division truncates toward zero`, `negative result`) | covered | — |
| FR-002 | Operanden mit optionalem Vorzeichen; einzelnes Vorzeichen wird abgelehnt | `internal/calc/calc.go:75` `parseInteger` (Vorzeichen `:80-82`, Ziffernprüfung `:83-90`) | `internal/calc/calc_test.go:12` `TestEvaluate` (`explicit plus sign`, `lone plus sign`, `lone minus sign`) | covered | — |
| FR-003 | Beliebige Genauigkeit über `math/big` | `internal/calc/calc.go:4-7` Import, `:42` `big.Int.Quo`, `:50-58` `Add`/`Sub`/`Mul`, `:91` `SetString` | `internal/calc/calc_test.go:12` `TestEvaluate` (`product beyond 64 bit`, `hundred digit operand is valid`) | covered | Beispiele decken >64 Bit ab; kein formaler Beweis, siehe NFR-001 |
| FR-004 | Maximal 100 Ziffern je Operand (ohne Vorzeichen); 100 akzeptiert, 101 mit `400` | `internal/calc/calc.go:17` `maxDigits = 100`, `:83` Längenprüfung | `internal/calc/calc_test.go:12` `TestEvaluate` (`hundred digit operand is valid`, `sign does not count as digit`, `operand too long`) | covered | Grenze und Ablehnung sind getestet; ein End-to-End-Test „101 Ziffern ⇒ HTTP 400" über `/api/calculate` fehlt (das `400`-Mapping ist nur generisch über `TestSubmitInvalidInputReturnsBadRequest` belegt). Optionaler Folge-Task F4. |
| FR-005 | `0` als Operand und als Divisor ablehnen | `internal/calc/calc.go:63` `parseOperand` (Null-Prüfung `:68-70`), `:34-43` Divisor-Prüfung `r.Sign() == 0` | `internal/calc/calc_test.go:12` `TestEvaluate` (`zero left operand`, `zero right operand`, `zero factors`, `zero operand wins over division`, `division by zero`, `division by zero nonzero dividend`); `internal/backend/handler_test.go:230` `TestInvalidCalculationReturnsClientFault` | covered | `5/0` liefert `ErrDivisionByZero`, `0+5` `ErrInvalidOperand`; beide werden nach außen als `INVALID_OPERAND` (400) gemappt (`internal/api/api.go:221-225`, `internal/frontend/frontend_test.go:263`) |
| FR-006 | Division gegen Null abschneiden | `internal/calc/calc.go:42` `new(big.Int).Quo(l, r)` (trunkiert gegen Null) | `internal/calc/calc_test.go:12` `TestEvaluate` (`division truncates toward zero`, `division truncates negative dividend`, `division truncates negative divisor`, `division truncates both negative`) | covered | Alle vier Vorzeichenkombinationen abgedeckt |
| FR-007 | Negative und Null-Ergebnisse sind gültig | `internal/calc/calc.go:50-59` (Rückgabe über `big.Int.String()`), `internal/api/api.go:74-79` `Result` mit `omitempty` | `internal/calc/calc_test.go:12` `TestEvaluate` (`negative result`, `zero result is valid`); `internal/api/api_test.go:230` `TestResultFound` | covered | Hinweis: `Result` nutzt `json:"result,omitempty"`, ein leeres Ergebnis wird also weggelassen; ein Ergebnis `"0"` ist nicht leer und bleibt sichtbar |
| FR-008 | Nicht unterstützte Syntax ablehnen (Klammern, Präzedenzketten, Freitext, Dezimalzahlen, wissenschaftliche Notation) | `internal/calc/calc.go:86-90` reine Ziffernprüfung je Operand; `:23-27` Operator-Weiche | `internal/calc/calc_test.go:12` `TestEvaluate` (`letters`, `decimal operand`, `unsupported operator`) | partial | Implementierung lehnt alles Nicht-Ziffern ab, aber nur 3 der 5 geforderten Fälle sind getestet: `(1+2)`, `1+2+3` (Präzedenzkette) und `1e3+2` fehlen. Folge-Task F8. |

## 2. Abdeckungstabelle NFR-001/NFR-002

| NFR | Kurztext | Umsetzung (Datei:Zeile/Funktion) | Test (Datei/Testname) | Status | Lücke/Folge |
|-----|----------|---------------------------------|-----------------------|--------|-------------|
| NFR-001 | Arithmetik für alle akzeptierten Eingaben exakt; Property-Tests gegen unabhängige Referenz | `internal/calc/calc.go:22` `Evaluate` auf `math/big` | `internal/calc/calc_test.go:12` `TestEvaluate` (Beispieltabelle, inkl. >64 Bit) | partial | Es gibt keine Property-Tests und keine unabhängige Referenzimplementierung, nur Beispiele. Folge-Task N1. |
| NFR-002 | Untrusted Input begrenzt und sicher geparst: 64 KiB, 100 Ziffern, kein DOCTYPE/externe Entities | `internal/backend/handler.go:30` `maxRequestBodyBytes = 64*1024`, `:105` `http.MaxBytesReader`; `internal/soap/soap.go:188` `openEnvelope` (Direktiven/Ablehnung `:198-199`), `:222` `nextStartElement`, `:239` `decodeChildren`; `internal/calc/calc.go:83` Ziffernlimit | `internal/backend/handler_test.go:250` `TestOversizedBodyIsClientError`; `internal/soap/soap_test.go:140` `TestDecodeRejectsExternalEntity`; `internal/calc/calc_test.go:12` `TestEvaluate` (`operand too long`) | partial | SOAP-Endpunkt und Rechner sind abgedeckt. Die öffentliche REST-API (`internal/api/api.go:140` `submit`) liest `r.Body` ohne Größenlimit (`json.NewDecoder`), es gibt keinen Test für übergroße JSON-Bodies. Folge-Task N2. |

Hinweis zur Statusdeutung: `covered` = umgesetzt und durch Tests belegt;
`partial` = umgesetzt oder teilweise umgesetzt, aber mindestens eine
Akzeptanzaussage ist nicht belegt; `missing` = keine Umsetzung.

## 3. Beobachtung zur Fehler-Matrix

FR-004/005/008 verlangen bei ungültiger Eingabe den HTTP-Status `400`. Der
SOAP-Backend antwortet bei ungültigen Berechnungen bewusst mit einem
SOAP-Client-Fault (`internal/backend/handler.go:122-126`, `writeFault` liefert
HTTP 500). Der `400`-Status entsteht erst auf dem REST-Pfad: Der Frontend-
Submitter bildet einen Client-Fault auf `InvalidInputError` ab
(`internal/frontend/frontend_test.go:263`) und `internal/api/api.go:221-225`
mappt das auf `400 INVALID_OPERAND`. Das ist konsistent mit der SOAP-Semantik,
aber die Kette ist nicht durch einen durchgängigen Test abgesichert.

## 4. Folge-Tasks

### F4 (optional) — End-to-End-Test: 101 Ziffern ergeben `400`

**Titel:** HTTP-Test für das 100-Ziffern-Limit über `/api/calculate`

**Akzeptanzkriterien:**
- [ ] Ein Test in `internal/api` (mit Fake-Submitter) und ein Test in
      `internal/frontend` reichen einen 101-ziffrigen Operanden durch.
- [ ] Der REST-Pfad antwortet mit `400` und `code = INVALID_OPERAND`.
- [ ] Ein 100-ziffriger Operand wird akzeptiert (`202`).

### F8 (empfohlen) — Syntaxablehnung vollständig testen

**Titel:** FR-008: Tests für Klammern, Präzedenzkette und wissenschaftliche Notation

**Akzeptanzkriterien:**
- [ ] `TestEvaluate` enthält Fälle für `(1+2)` (Klammern), `1+2+3`
      (Präzedenzkette, als Operand übergeben), `1.5+2` (Dezimal),
      `1e3+2` (wissenschaftliche Notation) und `one+two` (Freitext).
- [ ] Jeder Fall erwartet `ErrInvalidOperand` (bzw. `ErrUnsupportedOperator`
      für einen ungültigen Operator).
- [ ] Mindestens ein Fall wird über `/api/calculate` bis zum `400` geprüft.

### N1 (empfohlen) — Property-Test für die Arithmetik

**Titel:** NFR-001: Property-Test gegen eine unabhängige Referenz

**Akzeptanzkriterien:**
- [ ] Ein Test erzeugt zufällige Operanden (bis 100 Ziffern, Vorzeichen,
      nicht null) und Operatoren und vergleicht `Evaluate` mit einer
      unabhängigen Referenz auf `math/big`.
- [ ] Division wird gegen `Quo` (gegen Null) geprüft; der Divisor ist nie null.
- [ ] Der Test schlägt bei einer bewusst eingebauten Abweichung fehl
      (Mutationstest) und läuft deterministisch über einen festen Seed.

### N2 (empfohlen, Sicherheit) — Body-Limit in der REST-API

**Titel:** NFR-002: Request-Body der REST-API auf 64 KiB begrenzen

**Akzeptanzkriterien:**
- [ ] `internal/api/api.go` `submit` liest den Body über
      `http.MaxBytesReader` mit 64 KiB.
- [ ] Ein übergroßer Body liefert `413` oder `400` mit `code = INVALID_REQUEST`.
- [ ] Ein Test in `internal/api` deckt den übergroßen Body ab.

## 5. Zusammenfassung

| Status | Anzahl | Anforderungen |
|--------|--------|---------------|
| covered | 7 | FR-001, FR-002, FR-003, FR-004, FR-005, FR-006, FR-007 |
| partial | 3 | FR-008, NFR-001, NFR-002 |
| missing | 0 | — |

**Empfehlung:** Alle drei `partial`-Punkte gehören in den nächsten
Test-/Härtungs-Meilenstein (M4 oder früher): N2 ist eine Sicherheitslücke im
öffentlichen REST-Eingang und sollte vorgezogen werden. N1 und F8 sind
Testlücken ohne Verhaltensänderung; F4 ist optional und kann mit F8 zusammen
erledigt werden.
