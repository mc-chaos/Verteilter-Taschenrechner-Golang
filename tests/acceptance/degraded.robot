*** Settings ***
Documentation     Abnahmetests der degradierten Fälle: Timeout und Überlast.
...
...               Beide Fälle brauchen einen passend konfigurierten Stack und
...               werden sonst per Skip If übersprungen. Start und Ausführung
...               stehen in README.md.
Resource          resources/common.resource
Library           Browser
Suite Teardown    Run Keyword And Ignore Error    Close Browser    ALL


*** Test Cases ***
Timeout is shown
    [Documentation]    Nach dem Wartefenster zeigt die WebUI die Timeout-Meldung,
    ...                und der Verlauf bleibt sichtbar.
    [Tags]    degraded
    Skip If    '%{RESULT_WAIT=}' not in ('0s', '0')    Timeout-Fall nur mit RESULT_WAIT=0s oder 0.
    Open Calculator
    Submit Calculation    2    3
    Wait Until Keyword Succeeds    15s    0.5s    Timeout Hint Is Shown
    Wait Until Keyword Succeeds    15s    0.5s    History Shows Expression    2 + 3

Overload is shown
    [Documentation]    Bei erschöpfter Kapazität (503 OVERLOADED) zeigt die WebUI
    ...                den Wiederhol-Hinweis.
    [Tags]    degraded
    Skip If    '%{BACKEND_MAX_CONCURRENT=}' != '0'    Überlast-Fall nur mit BACKEND_MAX_CONCURRENT=0.
    Open Calculator
    Submit Calculation    2    3
    Wait Until Keyword Succeeds    15s    0.5s    Overload Hint Is Shown


*** Keywords ***
Open Calculator
    New Browser    ${BROWSER}    headless=True
    New Page    ${BASE_URL}

Submit Calculation
    [Arguments]    ${left}    ${right}
    Fill Text    id=operand-left    ${left}
    Fill Text    id=operand-right    ${right}
    Click    id=submit

Timeout Hint Is Shown
    ${hint}=    Get Text    id=readout-hint
    Should Match Regexp    ${hint}    ^(No result within five seconds[.]|Kein Ergebnis innerhalb von fünf Sekunden[.])$

History Shows Expression
    [Arguments]    ${expression}
    Wait For Elements State    id=log-list    visible
    ${entries}=    Get Text    id=log-list
    Should Contain    ${entries}    ${expression}

Overload Hint Is Shown
    Wait For Elements State    id=alert    visible
    ${code}=    Get Text    id=alert-code
    Should Be Equal    ${code}    OVERLOADED
    ${title}=    Get Text    id=alert-title
    Should Match Regexp    ${title}    ^(The service is busy[.] Please try again in a moment[.]|Der Dienst ist ausgelastet[.] Bitte gleich erneut versuchen[.])$
