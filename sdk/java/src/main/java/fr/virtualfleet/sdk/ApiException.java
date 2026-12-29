package fr.virtualfleet.sdk;

import java.util.Map;

/** The server refused a request. */
public final class ApiException extends RuntimeException {
    private static final long serialVersionUID = 1;

    /** The status of the HTTP answer. */
    public final int status;
    /** Stable and made for programs, such as not_found. Empty when it is not from VirtualFleet. */
    public final String code;
    public final transient Map<String, String> details;

    ApiException(int status, String code, String message, Map<String, String> details) {
        super(message == null || message.isEmpty() ? "the server answered " + status : message);
        this.status = status;
        this.code = code == null ? "" : code;
        this.details = details == null ? Map.of() : details;
    }
}
