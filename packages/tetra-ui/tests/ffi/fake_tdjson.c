/* Offline fixture for the four functions in the TDLib JSON C interface. */
#include <stdio.h>
#include <string.h>

static char output[256];
static const char *pending;

int td_create_client_id(void) {
    return 37;
}

void td_send(int client_id, const char *request) {
    if (client_id != 37) {
        return;
    }
    if (strcmp(request, "{\"@type\":\"getAuthorizationState\"}") == 0) {
        pending = "{\"@type\":\"authorizationStateReady\",\"@client_id\":37}";
    } else if (strcmp(request, "{\"@type\":\"close\"}") == 0) {
        pending = "{\"@type\":\"authorizationStateClosed\",\"@client_id\":37}";
    }
}

const char *td_receive(double timeout) {
    if (timeout < 0 || pending == NULL) {
        return NULL;
    }
    snprintf(output, sizeof(output), "%s", pending);
    pending = NULL;
    return output;
}

const char *td_execute(const char *request) {
    if (strcmp(request, "{\"@type\":\"setLogVerbosityLevel\",\"new_verbosity_level\":0}") != 0) {
        return NULL;
    }
    snprintf(output, sizeof(output), "%s", "{\"@type\":\"ok\"}");
    return output;
}
