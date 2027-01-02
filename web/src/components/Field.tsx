import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import { Field as BaseField } from "@base-ui/react/field";
import { Select as BaseSelect } from "@base-ui/react/select";
import { Slider as BaseSlider } from "@base-ui/react/slider";
import clsx from "clsx";
import { Check, ChevronDown, Eye, EyeOff, Search } from "lucide-react";
import { type ChangeEvent, type ComponentProps, type ReactNode, type Ref, useState } from "react";
import { useI18n } from "@/i18n/i18n";

export const control =
  "w-full min-h-10.5 max-sm:min-h-11 max-sm:text-[1rem]! rounded-md border border-field bg-surface px-3 text-ink placeholder:text-muted data-invalid:border-danger data-disabled:cursor-not-allowed data-disabled:opacity-50";

export type Common = {
  label: string;
  /** Help that stays visible under the control. */
  hint?: ReactNode;
  /** Says what is wrong and how to fix it. Replaces the hint. */
  error?: string;
  optional?: boolean;
  disabled?: boolean;
  /** The label is only read by screen readers: what is next to the field shows its purpose. */
  quietLabel?: boolean;
  className?: string;
};

export function Wrap({
  label,
  hint,
  error,
  optional,
  disabled,
  quietLabel,
  className,
  children,
}: Common & { children: ReactNode }) {
  const { t } = useI18n();
  return (
    <BaseField.Root
      invalid={!!error}
      disabled={disabled}
      data-spot={label}
      data-control=""
      className={clsx("flex min-w-0 flex-col gap-1.25", className)}
    >
      <BaseField.Label className={quietLabel ? "sr-only" : "font-medium"}>
        {label}
        {optional && <span className="font-normal text-muted"> ({t.optional})</span>}
      </BaseField.Label>
      {children}
      <Below hint={hint} error={error} />
    </BaseField.Root>
  );
}

function Below({ hint, error }: { hint?: ReactNode; error?: string }) {
  if (error) {
    return (
      <BaseField.Error match className="text-danger text-sm">
        {error}
      </BaseField.Error>
    );
  }
  return hint ? (
    <BaseField.Description className="m-0 text-muted text-sm">{hint}</BaseField.Description>
  ) : null;
}

type InputProps = Omit<ComponentProps<"input">, "onChange" | "value" | "defaultValue" | "className" | "size">;

export type TextFieldProps = Common &
  InputProps & {
    value: string;
    onValueChange: (value: string) => void;
    /** For names, addresses and commands. */
    mono?: boolean;
    /** Unit, after a short field. */
    unit?: string;
  };

export function TextField({
  label,
  hint,
  error,
  optional,
  disabled,
  quietLabel,
  className,
  mono,
  unit,
  value,
  onValueChange,
  ...rest
}: TextFieldProps) {
  const input = (
    <BaseField.Control
      {...rest}
      value={value}
      onValueChange={onValueChange}
      className={clsx(control, mono && "font-mono text-sm", unit && "w-24!")}
    />
  );
  return (
    <Wrap {...{ label, hint, error, optional, disabled, quietLabel, className }}>
      {unit ? (
        <span className="flex items-center gap-2.5">
          {input}
          <span className="text-muted">{unit}</span>
        </span>
      ) : (
        input
      )}
    </Wrap>
  );
}

export type PasswordFieldProps = Common & {
  /** `current-password` for a login: password managers need to know. */
  autoComplete?: "new-password" | "current-password";
  autoFocus?: boolean;
  /** For the window that gives it the focus. */
  input?: Ref<HTMLInputElement>;
  value: string;
  onValueChange: (value: string) => void;
};

/** It can be shown, so that a new password is typed only once. */
export function PasswordField({
  value,
  onValueChange,
  autoComplete = "new-password",
  autoFocus,
  input,
  ...common
}: PasswordFieldProps) {
  const { t } = useI18n();
  const [shown, setShown] = useState(false);
  const Icon = shown ? EyeOff : Eye;
  return (
    <Wrap {...common}>
      <span className="relative block">
        <BaseField.Control
          ref={input}
          type={shown ? "text" : "password"}
          autoComplete={autoComplete}
          autoFocus={autoFocus}
          autoCapitalize="off"
          spellCheck={false}
          value={value}
          onValueChange={onValueChange}
          className={clsx(control, "pr-12! font-mono text-sm")}
        />
        <button
          type="button"
          aria-label={t.password.show}
          aria-pressed={shown}
          disabled={common.disabled}
          onClick={() => setShown(!shown)}
          className="absolute inset-y-0 right-0 flex w-11 items-center justify-center rounded-md text-muted hover:text-ink"
        >
          <Icon aria-hidden size={18} />
        </button>
      </span>
    </Wrap>
  );
}

export type TextAreaFieldProps = Common & {
  value: string;
  onValueChange: (value: string) => void;
  rows?: number;
  placeholder?: string;
  mono?: boolean;
};

export function TextAreaField({
  rows = 5,
  mono,
  value,
  onValueChange,
  placeholder,
  ...common
}: TextAreaFieldProps) {
  return (
    <Wrap {...common}>
      <BaseField.Control
        value={value}
        onValueChange={onValueChange}
        placeholder={placeholder}
        render={<textarea rows={rows} />}
        className={clsx(control, "resize-y py-2.5", mono && "font-mono text-xs")}
      />
    </Wrap>
  );
}

export type FileFieldProps = Common & {
  /** Such as `.pem,.crt`. */
  accept?: string;
  /** The text of the chosen file, empty when there is none. */
  onRead: (text: string) => void;
};

/** A text file of this computer. */
export function FileField({ accept, onRead, ...common }: FileFieldProps) {
  return (
    <Wrap {...common}>
      <BaseField.Control
        type="file"
        accept={accept}
        onChange={async (e: ChangeEvent<HTMLInputElement>) =>
          onRead((await e.target.files?.[0]?.text()) ?? "")
        }
        className={clsx(
          control,
          "py-1.75 file:mr-3 file:rounded-sm file:border-0 file:bg-track file:px-2.5 file:py-1 file:text-ink",
        )}
      />
    </Wrap>
  );
}

export type SearchFieldProps = InputProps & {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  className?: string;
};

/** The label is only read by screen readers: the icon and the placeholder show the purpose. */
export function SearchField({ label, value, onValueChange, className, ...rest }: SearchFieldProps) {
  return (
    <label className={clsx("relative flex min-w-0 items-center", className)}>
      <span className="sr-only">{label}</span>
      <Search aria-hidden size={16} className="pointer-events-none absolute left-3 text-muted" />
      <input
        type="search"
        placeholder={label}
        {...rest}
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
        className={clsx(control, "pl-9")}
      />
    </label>
  );
}

/** The note only shows in the open list, under the label. */
export type Option<V extends string> = { value: V; label: string; note?: string; disabled?: boolean };

export type SelectFieldProps<V extends string> = Common & {
  options: readonly Option<V>[];
  value: V;
  onValueChange: (value: V) => void;
  ref?: Ref<HTMLElement>;
};

export function SelectField<V extends string>({
  options,
  value,
  onValueChange,
  ref,
  ...common
}: SelectFieldProps<V>) {
  return (
    <Wrap {...common}>
      <BaseSelect.Root
        items={options}
        value={value}
        onValueChange={(next) => next !== null && onValueChange(next as V)}
      >
        <BaseSelect.Trigger
          ref={ref as Ref<HTMLButtonElement>}
          className={clsx(control, "flex items-center justify-between gap-2 text-left hover:bg-hover")}
        >
          <BaseSelect.Value className="truncate" />
          <BaseSelect.Icon className="flex-none text-muted">
            <ChevronDown aria-hidden size={16} />
          </BaseSelect.Icon>
        </BaseSelect.Trigger>
        <BaseSelect.Portal>
          <BaseSelect.Positioner sideOffset={4} alignItemWithTrigger={false} className="z-50 outline-none">
            <BaseSelect.Popup className="max-h-(--available-height) min-w-(--anchor-width) max-w-(--available-width) overflow-y-auto rounded-md border border-line bg-surface py-1 text-ink shadow-popup outline-none">
              <BaseSelect.List aria-label={common.label}>
                {options.map((o) => (
                  <BaseSelect.Item
                    key={o.value}
                    value={o.value}
                    disabled={o.disabled}
                    className="flex min-h-9 cursor-default items-center gap-2 px-3 outline-none data-highlighted:bg-accent-soft data-selected:font-semibold data-disabled:opacity-50"
                  >
                    <span className="w-4 flex-none">
                      <BaseSelect.ItemIndicator>
                        <Check aria-hidden size={16} />
                      </BaseSelect.ItemIndicator>
                    </span>
                    <span className="min-w-0">
                      <BaseSelect.ItemText>{o.label}</BaseSelect.ItemText>
                      {o.note && (
                        <span className="block break-words pb-1 font-normal text-muted text-sm">
                          {o.note}
                        </span>
                      )}
                    </span>
                  </BaseSelect.Item>
                ))}
              </BaseSelect.List>
            </BaseSelect.Popup>
          </BaseSelect.Positioner>
        </BaseSelect.Portal>
      </BaseSelect.Root>
    </Wrap>
  );
}

export type SliderFieldProps = {
  label: string;
  value: number;
  onValueChange: (value: number) => void;
  min: number;
  max: number;
  step?: number;
  /** Readable value, with its unit. */
  format: (value: number) => string;
  disabled?: boolean;
  className?: string;
};

export function SliderField({ label, value, onValueChange, format, className, ...rest }: SliderFieldProps) {
  return (
    <BaseSlider.Root
      {...rest}
      value={value}
      onValueChange={(next) => onValueChange(next as number)}
      className={clsx("flex min-w-0 flex-col gap-1.25 data-disabled:opacity-50", className)}
    >
      <div className="flex justify-between gap-3">
        <BaseSlider.Label className="font-medium">{label}</BaseSlider.Label>
        <BaseSlider.Value className="font-semibold">{() => format(value)}</BaseSlider.Value>
      </div>
      <BaseSlider.Control className="flex h-7 touch-none items-center px-2.5">
        <BaseSlider.Track className="h-1.5 w-full rounded-sm bg-field">
          <BaseSlider.Indicator className="rounded-sm bg-gauge" />
          <BaseSlider.Thumb
            getAriaValueText={(_, v) => format(v)}
            className="size-5 rounded-full border-2 border-surface bg-action shadow-popup has-focus-visible:outline-3 has-focus-visible:outline-accent has-focus-visible:outline-offset-2"
          />
        </BaseSlider.Track>
      </BaseSlider.Control>
    </BaseSlider.Root>
  );
}

const box =
  "flex size-4.5 flex-none items-center justify-center rounded-sm border border-field bg-surface text-on-action data-checked:border-action data-checked:bg-action data-indeterminate:border-action data-indeterminate:bg-action data-disabled:cursor-not-allowed data-disabled:opacity-50";

export type CheckboxProps = {
  "aria-label"?: string;
  checked: boolean;
  indeterminate?: boolean;
  disabled?: boolean;
  onCheckedChange: (checked: boolean) => void;
};

/** Alone in a table cell. In a form, use CheckboxField. */
export function Checkbox(props: CheckboxProps) {
  return (
    <BaseCheckbox.Root {...props} className={box}>
      <BaseCheckbox.Indicator>
        {props.indeterminate ? (
          <span className="block h-0.5 w-2.5 bg-current" />
        ) : (
          <Check aria-hidden size={14} strokeWidth={3} />
        )}
      </BaseCheckbox.Indicator>
    </BaseCheckbox.Root>
  );
}

export type CheckboxFieldProps = Omit<Common, "optional"> & Omit<CheckboxProps, "aria-label">;

export function CheckboxField({ label, hint, error, disabled, className, ...rest }: CheckboxFieldProps) {
  return (
    <BaseField.Root
      invalid={!!error}
      disabled={disabled}
      data-spot={label}
      data-control=""
      className={clsx("flex items-start gap-2", className)}
    >
      <span className="flex h-6 items-center">
        <Checkbox {...rest} disabled={disabled} />
      </span>
      <span className="flex min-w-0 flex-col">
        <BaseField.Label className="font-medium leading-6">{label}</BaseField.Label>
        <Below hint={hint} error={error} />
      </span>
    </BaseField.Root>
  );
}
