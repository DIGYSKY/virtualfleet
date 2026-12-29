package fr.virtualfleet.sdk;

import java.nio.file.Path;
import java.time.Duration;

/** The settings of a client. */
public class Options {
    /** The certificate of the server, in PEM, when the system does not know it. */
    public Path ca;
    /** How long to wait for an answer to start. */
    public Duration timeout = Duration.ofSeconds(90);
}
