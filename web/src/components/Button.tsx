import { Button as BaseButton } from "@base-ui/react/button";
import { Popover as BasePopover } from "@base-ui/react/popover";
import clsx from "clsx";
import { LoaderCircle } from "lucide-react";
import { type ComponentProps, type ReactNode, useId } from "react";

export type ButtonVariant = "primary" | "secondary" | "danger" | "quiet";
export type ButtonSize = "xs" | "sm" | "md";

const variants: Record<ButtonVariant, string> = {
  primary: "bg-action text-on-action font-semibold hover:not-data-disabled:bg-action-hover",
  secondary: "border border-field bg-surface text-ink font-medium hover:not-data-disabled:bg-hover",
  danger: "bg-danger-action text-on-action font-semibold hover:not-data-disabled:bg-danger-action-hover",
  quiet: "bg-transparent text-accent font-semibold hover:not-data-disabled:bg-hover",
};
const sizes: Record<ButtonSize, string> = {
  xs: "min-h-7 px-3 max-sm:min-h-11",
  sm: "min-h-8.5 px-3 max-sm:min-h-11",
  md: "min-h-10 px-4 max-sm:min-h-11",
};

/** Same look for a button and for a link that starts an action. */
export function buttonClass(variant: ButtonVariant = "secondary", size: ButtonSize = "md", extra?: string) {
  return clsx(
    "inline-flex select-none items-center justify-center gap-2 whitespace-nowrap rounded-md no-underline transition-colors data-disabled:cursor-not-allowed data-disabled:opacity-50",
    variants[variant],
    sizes[size],
    extra,
  );
}

export type ButtonProps = Omit<ComponentProps<"button">, "className"> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  /** The action is running: the button keeps the focus but no longer reacts. */
  busy?: boolean;
  /** Disabled for a moment only: the focus stays here. */
  focusableWhenDisabled?: boolean;
  icon?: ReactNode;
  className?: string;
  /** Why the role does not allow it: the button stays visible, does nothing, and says so. */
  denied?: string;
};

export function Button({
  variant,
  size,
  busy,
  focusableWhenDisabled = busy,
  icon,
  disabled,
  className,
  children,
  denied,
  ...rest
}: ButtonProps) {
  if (denied) {
    return (
      <Denied reason={denied} label={rest["aria-label"]} className={buttonClass(variant, size, className)}>
        {icon}
        {children}
      </Denied>
    );
  }
  return (
    <BaseButton
      type="button"
      {...rest}
      disabled={disabled || busy}
      focusableWhenDisabled={focusableWhenDisabled}
      aria-busy={busy || undefined}
      className={buttonClass(variant, size, className)}
    >
      {busy ? <LoaderCircle aria-hidden size={16} className="animate-spin" /> : icon}
      {children}
    </BaseButton>
  );
}

/** A pointer, the keyboard or a finger show the reason. A screen reader says it with the name. */
function Denied({
  reason,
  label,
  className,
  children,
}: {
  reason: string;
  label?: string;
  className: string;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <BasePopover.Root>
      <BasePopover.Trigger
        openOnHover
        delay={150}
        type="button"
        aria-label={label}
        aria-disabled
        aria-describedby={id}
        data-disabled=""
        className={className}
      >
        {children}
      </BasePopover.Trigger>
      <span id={id} hidden>
        {reason}
      </span>
      <BasePopover.Portal>
        <BasePopover.Positioner sideOffset={6} className="z-50 outline-none">
          <BasePopover.Popup
            initialFocus={false}
            className="max-w-72 rounded-md border border-line bg-surface px-3 py-2 text-ink text-sm shadow-popup outline-none"
          >
            <BasePopover.Description className="m-0">{reason}</BasePopover.Description>
          </BasePopover.Popup>
        </BasePopover.Positioner>
      </BasePopover.Portal>
    </BasePopover.Root>
  );
}

export type IconButtonProps = Omit<
  ButtonProps,
  "icon" | "children" | "variant" | "busy" | "focusableWhenDisabled" | "denied"
> & {
  /** Read by screen readers and shown on hover. */
  label: string;
  children: ReactNode;
};

export function IconButton({ label, size = "md", className, children, ...rest }: IconButtonProps) {
  return (
    <BaseButton
      type="button"
      title={label}
      aria-label={label}
      {...rest}
      className={clsx(
        "inline-flex flex-none items-center justify-center rounded-md text-ink transition-colors hover:not-data-disabled:bg-hover data-disabled:cursor-not-allowed data-disabled:opacity-50",
        size === "sm" ? "size-8 max-sm:size-11" : "size-10 max-sm:size-11",
        className,
      )}
    >
      {children}
    </BaseButton>
  );
}
