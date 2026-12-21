*** Settings ***
Documentation     Abnahmetests des SOAP-1.1-Endpunkts des Backends gegen
...               docs/specs/calculator.wsdl.
...
...               Voraussetzung: der Stack läuft (siehe README.md) und ist
...               unter ${BASE_URL} erreichbar.
...
...               Festgelegte Fehlerbilder (aus dem Handler abgeleitet):
...               - Kaputtes XML: SOAP Fault (HTTP 500), faultcode Client.
...               - Body größer 64 KiB: HTTP 413 (Limit wird vor dem
...                 XML-Parsen geprüft).
...               - Falscher Content-Type: HTTP 415 (wird vor SOAPAction
...                 geprüft).
Resource          resources/common.resource
Library           RequestsLibrary

Suite Setup       Create Session    soap    ${BASE_URL}
Suite Teardown    Delete All Sessions


*** Variables ***
${SOAP_ENDPOINT}        /ws/calculator
${SOAP_ACTION}          urn:verteilter-taschenrechner:soap:v1#SubmitCalculation
${SOAP_CONTENT_TYPE}    text/xml; charset=utf-8
${SOAP_NAMESPACE}       urn:verteilter-taschenrechner:soap:v1


*** Test Cases ***
Gültige SOAP-Anfrage wird angenommen
    [Tags]    soap    positive
    [Documentation]    Eine wohlgeformte SubmitCalculation-Envelope mit
    ...                SOAPAction und text/xml liefert HTTP 200, eine
    ...                SubmitCalculationResponse mit accepted=true und
    ...                nichtleerer calculationId.
    ${response}=    Submit Calculation    2    3    +
    Should Be Equal As Integers    ${response.status_code}    200
    ${parsed}=    Parse Xml    ${response.text}
    ${has_response}=    Evaluate    $parsed.find('.//{*}SubmitCalculationResponse') is not None
    Should Be True    ${has_response}    Keine SubmitCalculationResponse: ${response.text}
    ${accepted}=    Evaluate    $parsed.find('.//{*}accepted').text
    Should Be Equal As Strings    ${accepted}    true
    ${calculation_id}=    Evaluate    $parsed.find('.//{*}calculationId').text
    Should Not Be Empty    ${calculation_id}

Ungültiger Operand liefert SOAP-Fault
    [Tags]    soap    negative
    [Documentation]    Der Operand 0 ist ungültig; die Antwort ist ein SOAP
    ...                Fault mit faultcode Client und nichtleerem faultstring.
    ${response}=    Submit Calculation    0    5    +
    Should Be Soap Fault    ${response}

Division durch null liefert SOAP-Fault
    [Tags]    soap    negative
    [Documentation]    5 / 0 ist ungültig; die Antwort ist ein SOAP Fault mit
    ...                faultcode Client und nichtleerem faultstring.
    ${response}=    Submit Calculation    5    0    /
    Should Be Soap Fault    ${response}

Kaputtes XML liefert SOAP-Fault
    [Tags]    soap    negative
    [Documentation]    Festgelegt: kein wohlgeformtes XML führt zu einem SOAP
    ...                Fault (HTTP 500) mit faultcode Client, nicht zu HTTP 400.
    ${headers}=    Soap Headers
    ${response}=    POST On Session    soap    ${SOAP_ENDPOINT}
    ...    data=<not-well-formed
    ...    headers=${headers}
    ...    expected_status=any
    Should Be Soap Fault    ${response}

Body größer 64 KiB wird abgelehnt
    [Tags]    soap    negative
    [Documentation]    Der Handler begrenzt den Body auf 64 KiB und antwortet
    ...                aus dem Requests-Fehlerpfad mit HTTP 413, bevor er das
    ...                XML parst.
    ${envelope}=    Build Envelope    2    3    +
    ${padding}=    Evaluate    ' ' * (70 * 1024)
    ${body}=    Catenate    SEPARATOR=    ${envelope}    ${padding}
    ${headers}=    Soap Headers
    ${response}=    POST On Session    soap    ${SOAP_ENDPOINT}
    ...    data=${body}
    ...    headers=${headers}
    ...    expected_status=any
    Should Be Equal As Integers    ${response.status_code}    413

Falscher Content-Type wird abgelehnt
    [Tags]    soap    negative
    [Documentation]    Der Handler prüft den Content-Type vor der SOAPAction und
    ...                antwortet ohne SOAP-Fault mit HTTP 415.
    ${envelope}=    Build Envelope    2    3    +
    ${headers}=    Create Dictionary
    ...    Content-Type=application/json
    ...    SOAPAction=${SOAP_ACTION}
    ${response}=    POST On Session    soap    ${SOAP_ENDPOINT}
    ...    data=${envelope}
    ...    headers=${headers}
    ...    expected_status=any
    Should Be Equal As Integers    ${response.status_code}    415


*** Keywords ***
Soap Headers
    [Documentation]    Header für eine SOAP-1.1-Anfrage.
    ${headers}=    Create Dictionary
    ...    Content-Type=${SOAP_CONTENT_TYPE}
    ...    SOAPAction=${SOAP_ACTION}
    RETURN    ${headers}

Build Envelope
    [Documentation]    Baut eine SOAP-1.1-Envelope für SubmitCalculation.
    [Arguments]    ${operator}    ${left}    ${right}
    ${envelope}=    Catenate    SEPARATOR=
    ...    <?xml version="1.0" encoding="UTF-8"?>
    ...    <soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
    ...    <soap:Body>
    ...    <SubmitCalculation xmlns="${SOAP_NAMESPACE}">
    ...    <operator>${operator}</operator>
    ...    <left>${left}</left>
    ...    <right>${right}</right>
    ...    </SubmitCalculation>
    ...    </soap:Body>
    ...    </soap:Envelope>
    RETURN    ${envelope}

Submit Calculation
    [Documentation]    Sendet eine SubmitCalculation-Anfrage und gibt die
    ...                Antwort zurück (jeder HTTP-Status wird akzeptiert).
    [Arguments]    ${left}    ${right}    ${operator}
    ${envelope}=    Build Envelope    ${operator}    ${left}    ${right}
    ${headers}=    Soap Headers
    ${response}=    POST On Session    soap    ${SOAP_ENDPOINT}
    ...    data=${envelope}
    ...    headers=${headers}
    ...    expected_status=any
    RETURN    ${response}

Parse Xml
    [Documentation]    Parst einen XML-Text und gibt das Wurzelelement zurück.
    [Arguments]    ${text}
    ${parsed}=    Evaluate    xml.etree.ElementTree.fromstring($text)
    ...    modules=xml.etree.ElementTree
    RETURN    ${parsed}

Should Be Soap Fault
    [Documentation]    Prüft einen SOAP-1.1-Fault: HTTP 500, Fault-Element,
    ...                faultcode Client-nah, nichtleerer faultstring.
    [Arguments]    ${response}
    Should Be Equal As Integers    ${response.status_code}    500
    ${parsed}=    Parse Xml    ${response.text}
    ${has_fault}=    Evaluate    $parsed.find('.//{*}Fault') is not None
    Should Be True    ${has_fault}    Kein SOAP-Fault: ${response.text}
    ${code}=    Evaluate    $parsed.find('.//{*}faultcode').text
    Should Start With    ${code}    Client
    ${message}=    Evaluate    $parsed.find('.//{*}faultstring').text
    Should Not Be Empty    ${message}
