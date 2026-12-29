package fr.virtualfleet.sdk;

import com.fasterxml.jackson.annotation.JsonAnyGetter;
import com.fasterxml.jackson.annotation.JsonAnySetter;
import com.fasterxml.jackson.annotation.JsonInclude;
import java.util.LinkedHashMap;
import java.util.Map;

/** What all the types have. */
@JsonInclude(JsonInclude.Include.NON_NULL)
public abstract class Data {
    /**
     * The fields that this version does not know. In a request, they are sent as they are, even
     * null: that is how a change takes a setting back to its default value.
     */
    @JsonAnySetter
    @JsonAnyGetter
    @JsonInclude(content = JsonInclude.Include.ALWAYS)
    public Map<String, Object> extraFields = new LinkedHashMap<>();

    @Override
    public String toString() {
        return getClass().getSimpleName() + Core.JSON.valueToTree(this);
    }
}
