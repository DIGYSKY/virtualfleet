package fr.virtualfleet.sdk;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.security.GeneralSecurityException;
import java.security.KeyStore;
import java.security.cert.Certificate;
import java.security.cert.CertificateFactory;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import javax.net.ssl.SSLContext;
import javax.net.ssl.TrustManagerFactory;

/** Requests, errors and streams. The methods of the API are in {@link VirtualFleet}. */
abstract class Core {
    static final ObjectMapper JSON = new ObjectMapper().disable(DeserializationFeature.FAIL_ON_UNKNOWN_PROPERTIES);

    private final HttpClient client;
    private final String base;
    private final String token;
    private final Options options;

    Core(String url, String token, Options options) {
        this.base = url.replaceAll("/+$", "") + "/api/v1";
        this.token = token;
        this.options = options;
        HttpClient.Builder builder = HttpClient.newBuilder()
                .version(HttpClient.Version.HTTP_1_1)
                .connectTimeout(options.timeout);
        if (options.ca != null) {
            builder.sslContext(trusting(options));
        }
        this.client = builder.build();
    }

    private static SSLContext trusting(Options options) {
        try (InputStream pem = Files.newInputStream(options.ca)) {
            Collection<? extends Certificate> known = CertificateFactory.getInstance("X.509").generateCertificates(pem);
            KeyStore store = KeyStore.getInstance(KeyStore.getDefaultType());
            store.load(null, null);
            int number = 0;
            for (Certificate certificate : known) {
                store.setCertificateEntry("ca" + number++, certificate);
            }
            TrustManagerFactory trust = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());
            trust.init(store);
            SSLContext context = SSLContext.getInstance("TLS");
            context.init(null, trust.getTrustManagers(), null);
            return context;
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        } catch (GeneralSecurityException e) {
            throw new IllegalArgumentException(options.ca + " is not a certificate", e);
        }
    }

    /** Waits until an operation ends, and gives its final state. */
    public Types.Operation wait(Types.Operation operation) {
        Types.GetOperationOptions longer = new Types.GetOperationOptions();
        longer.wait = 30L;
        while (!"succeeded".equals(operation.status)) {
            if ("failed".equals(operation.status)) {
                throw new OperationFailedException(operation);
            }
            operation = getOperation(operation.id, longer);
        }
        return operation;
    }

    public abstract Types.Operation getOperation(String id, Types.GetOperationOptions options);

    static String segment(Object value) {
        if (value == null || value.toString().isEmpty()) {
            throw new IllegalArgumentException("a name is missing");
        }
        return URLEncoder.encode(value.toString(), StandardCharsets.UTF_8).replace("+", "%20");
    }

    <T> T json(String verb, String path, Query query, Object body, TypeReference<T> type) {
        byte[] data = bytes(verb, path, query, body);
        try {
            return data.length == 0 ? null : JSON.readValue(data, type);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    void nothing(String verb, String path, Query query, Object body) {
        bytes(verb, path, query, body);
    }

    String text(String verb, String path, Query query, Object body) {
        return new String(bytes(verb, path, query, body), StandardCharsets.UTF_8);
    }

    byte[] bytes(String verb, String path, Query query, Object body) {
        return read(send(verb, path, query, body, "application/json"));
    }

    <T> Events<T> stream(String verb, String path, Query query, Object body, TypeReference<T> type) {
        return new Events<>(send(verb, path, query, body, "text/event-stream").body(), type);
    }

    private static byte[] read(HttpResponse<InputStream> response) {
        try (InputStream body = response.body()) {
            return body.readAllBytes();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    private HttpResponse<InputStream> send(String verb, String path, Query query, Object body, String accept) {
        HttpResponse<InputStream> response;
        try {
            HttpRequest.Builder request = HttpRequest.newBuilder(URI.create(base + path + query))
                    .timeout(options.timeout)
                    .header("Accept", accept)
                    .header("User-Agent", "virtualfleet-sdk-java");
            if (token != null && !token.isEmpty()) {
                request.header("Authorization", "Bearer " + token);
            }
            if (body == null) {
                request.method(verb, HttpRequest.BodyPublishers.noBody());
            } else {
                request.header("Content-Type", "application/json");
                request.method(verb, HttpRequest.BodyPublishers.ofByteArray(JSON.writeValueAsBytes(body)));
            }
            response = client.send(request.build(), HttpResponse.BodyHandlers.ofInputStream());
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("interrupted", e);
        }
        if (response.statusCode() >= 200 && response.statusCode() < 300) {
            return response;
        }
        throw refusal(response.statusCode(), read(response));
    }

    private static ApiException refusal(int status, byte[] data) {
        try {
            JsonNode problem = JSON.readTree(data);
            if (problem.isObject()) {
                Map<String, String> details = JSON.convertValue(problem.get("details"), new TypeReference<>() {});
                return new ApiException(status, problem.path("code").asText(), problem.path("message").asText(), details);
            }
        } catch (JsonProcessingException e) {
            // Not from VirtualFleet: a relay in front of it, for example.
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        return new ApiException(status, "", "", null);
    }

    /** The query of an address. */
    static final class Query {
        private final StringBuilder text = new StringBuilder();

        Query add(String name, Object value) {
            for (Object item : value instanceof List<?> list ? list : java.util.Arrays.asList(value)) {
                if (item != null) {
                    text.append(text.length() == 0 ? '?' : '&').append(name).append('=');
                    text.append(URLEncoder.encode(item.toString(), StandardCharsets.UTF_8));
                }
            }
            return this;
        }

        @Override
        public String toString() {
            return text.toString();
        }
    }
}
