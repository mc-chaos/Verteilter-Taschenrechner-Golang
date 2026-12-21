*** Settings ***
Documentation     Abnahmetest der Retention: der history-worker löscht alte
...               Berechnungen, sodass höchstens HISTORY_KEEP Einträge bleiben.
...
...               Voraussetzung: der Stack läuft (siehe README.md) und ist
...               unter ${BASE_URL} erreichbar. Damit der Prune über die API
...               beobachtbar ist, muss HISTORY_KEEP kleiner als das API-Limit
...               (10) sein und HISTORY_INTERVAL klein (z. B. 2s); sonst
...               überspringt die Suite den Prune-Nachweis.
Resource          resources/common.resource
Library           RequestsLibrary
Library           Collections

Suite Setup       Create Session    calculator    ${BASE_URL}


*** Variables ***
# Wert des Stacks aus der lokalen Umgebungsdatei; muss zum history-worker
# passen, deshalb liest die Suite ihn aus der Umgebung des Robot-Prozesses.
${HISTORY_KEEP}         %{HISTORY_KEEP=10}
# Hartes Limit von GET /api/history (internal/api/api.go, historyLimit).
${HISTORY_API_LIMIT}    10
# Zeitlimit für das Warten auf den nächsten Prune-Lauf.
${RETENTION_TIMEOUT}    90
${RETENTION_POLL}       1


*** Test Cases ***
Retention löscht Einträge jenseits von HISTORY_KEEP
    [Tags]    retention
    [Documentation]    Zwölf Berechnungen werden nacheinander angelegt. Danach
    ...                wartet die Suite, bis GET /api/history nur noch die
    ...                neuesten HISTORY_KEEP Einträge enthält – neueste zuerst –
    ...                und die ältesten IDs verschwunden sind.
    ...
    ...                HISTORY_KEEP muss kleiner als das API-Limit sein: sonst
    ...                kappt bereits GET /api/history die Antwort auf zehn
    ...                Einträge, und ein ausgefallener Prune bliebe unsichtbar.
    ${keep}=    Convert To Integer    ${HISTORY_KEEP}
    Skip If    ${keep} >= ${HISTORY_API_LIMIT}
    ...    HISTORY_KEEP=${keep} >= API-Limit ${HISTORY_API_LIMIT}: der Prune ist über /api/history nicht beobachtbar; HISTORY_KEEP kleiner setzen.
    ${ids}=    Create Twelve Calculations
    Wait Until Keyword Succeeds    ${RETENTION_TIMEOUT}s    ${RETENTION_POLL}s
    ...    History Is Pruned To    ${ids}    ${keep}


*** Keywords ***
Create Twelve Calculations
    [Documentation]    Legt zwölf Berechnungen 2+3 sequenziell an, wartet je ID
    ...                auf das Ergebnis und liefert die IDs in Anlage-Reihenfolge.
    ${ids}=    Create List
    FOR    ${index}    IN RANGE    12
        ${payload}=    Create Dictionary    operator=+    left=2    right=3
        ${accepted}=    POST On Session    calculator    /api/calculate
        ...    json=${payload}    expected_status=202
        ${calculation_id}=    Get From Dictionary    ${accepted.json()}    calculation_id
        Append To List    ${ids}    ${calculation_id}
        Wait For Calculation    ${calculation_id}    5
    END
    RETURN    ${ids}

Wait For Calculation
    [Documentation]    Pollt GET /api/results/<id> bis Status done und prüft
    ...                das erwartete Ergebnis. Scheitert nach ${POLL_TIMEOUT} s.
    [Arguments]    ${calculation_id}    ${expected}
    ${deadline}=    Evaluate    time.time() + ${POLL_TIMEOUT}    modules=time
    WHILE    True
        ${response}=    GET On Session    calculator    /api/results/${calculation_id}
        Should Be Equal As Integers    ${response.status_code}    200
        ${body}=    Set Variable    ${response.json()}
        ${status}=    Get From Dictionary    ${body}    status
        IF    '${status}' == 'done'
            ${result}=    Get From Dictionary    ${body}    result
            Should Be Equal As Strings    ${result}    ${expected}
            RETURN
        END
        ${now}=    Evaluate    time.time()    modules=time
        IF    ${now} > ${deadline}
            Fail    Kein Ergebnis innerhalb von ${POLL_TIMEOUT} s: ${body}
        END
        Sleep    ${POLL_INTERVAL}
    END

History Is Pruned To
    [Documentation]    Prüft, dass GET /api/history genau ${keep} Einträge
    ...                liefert, neueste zuerst, und zwar die zuletzt
    ...                angelegten IDs. Schlägt fehl, solange der Prune noch
    ...                nicht gelaufen ist.
    [Arguments]    ${ids}    ${keep}
    ${history}=    GET On Session    calculator    /api/history
    Should Be Equal As Integers    ${history.status_code}    200
    ${entries}=    Set Variable    ${history.json()}
    Length Should Be    ${entries}    ${keep}
    ${entry_ids}=    Evaluate    [entry['calculation_id'] for entry in $entries]
    ${expected}=    Evaluate    list(reversed($ids))[:$keep]
    Should Be Equal    ${entry_ids}    ${expected}
    ${created}=    Evaluate
    ...    [datetime.datetime.fromisoformat(entry['created_at'].replace('Z', '+00:00')) for entry in $entries]
    ...    modules=datetime
    ${sorted}=    Evaluate    sorted($created, reverse=True)
    Should Be Equal    ${created}    ${sorted}
