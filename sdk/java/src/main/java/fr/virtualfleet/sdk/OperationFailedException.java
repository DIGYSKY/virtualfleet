package fr.virtualfleet.sdk;

/** An operation ended on a failure. */
public final class OperationFailedException extends RuntimeException {
    private static final long serialVersionUID = 1;

    public final transient Types.Operation operation;

    OperationFailedException(Types.Operation operation) {
        super(operation.error == null ? "the operation " + operation.id + " failed" : operation.error);
        this.operation = operation;
    }
}
