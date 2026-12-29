package fr.virtualfleet.sdk;

import com.fasterxml.jackson.core.type.TypeReference;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.Iterator;
import java.util.NoSuchElementException;

/** What comes from the server as it happens. Close it when it is no longer read. */
public final class Events<T> implements Iterator<T>, Iterable<T>, AutoCloseable {
    private final BufferedReader lines;
    private final TypeReference<T> type;
    private T next;
    private boolean ended;

    Events(InputStream body, TypeReference<T> type) {
        this.lines = new BufferedReader(new InputStreamReader(body, StandardCharsets.UTF_8));
        this.type = type;
    }

    /** Waits for the next item, and tells whether there is one. */
    @Override
    public boolean hasNext() {
        if (next == null && !ended) {
            try {
                next = read();
            } catch (IOException e) {
                close();
                throw new UncheckedIOException(e);
            }
            if (next == null) {
                close();
            }
        }
        return next != null;
    }

    @Override
    public T next() {
        if (!hasNext()) {
            throw new NoSuchElementException();
        }
        T item = next;
        next = null;
        return item;
    }

    private T read() throws IOException {
        String kind = "";
        StringBuilder data = new StringBuilder();
        for (String line; (line = lines.readLine()) != null; ) {
            if (line.isEmpty()) {
                if (kind.equals("end")) {
                    return null;
                }
                if (data.length() > 0) {
                    return Core.JSON.readValue(data.toString(), type);
                }
                kind = "";
            } else if (line.startsWith("event:")) {
                kind = line.substring(6).trim();
            } else if (line.startsWith("data:")) {
                data.append(line.substring(5)).append('\n');
            }
        }
        return null;
    }

    /** Can be read only once. */
    @Override
    public Iterator<T> iterator() {
        return this;
    }

    @Override
    public void close() {
        ended = true;
        try {
            lines.close();
        } catch (IOException e) {
            // It was only read.
        }
    }
}
