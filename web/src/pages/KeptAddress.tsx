import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ask, type InstanceDetail } from "@/api/client";
import { networksQuery } from "@/api/queries";
import { useErrorText, useFollow } from "@/app/actions";
import { useRights } from "@/app/rights";
import { Button } from "@/components/Button";
import { useToast } from "@/components/Toast";
import { useI18n } from "@/i18n/i18n";

/** Where the address of a VM comes from, and whether it stays. */
export function KeptAddress({ i }: { i: InstanceDetail }) {
  const { t } = useI18n();
  const toast = useToast();
  const client = useQueryClient();
  const errorText = useErrorText();
  const follow = useFollow();
  const { denied } = useRights();
  const { data: networks } = useQuery(networksQuery);
  const [asking, setAsking] = useState(false);
  const card = i.networks?.[0];
  if (i.type !== "vm" || !card) return null;
  const address = card.address?.split(", ").find((a) => a.includes("."));
  const bridge =
    !i.parent &&
    networks?.items.find((n) => n.engine === "libvirt" && n.name === card.name)?.kind === "bridge";
  if (!address && !card.reserved) return null;

  const set = async (reserved_ip: string) => {
    setAsking(true);
    try {
      const asked = await ask(
        api.PATCH("/instances/{name}", { params: { path: { name: i.name } }, body: { reserved_ip } }),
      );
      if ("id" in asked) await follow(asked);
      await client.invalidateQueries({ queryKey: ["instances"] });
    } catch (error) {
      toast.failure(t.done.failed.change(i.name), errorText(error));
    } finally {
      setAsking(false);
    }
  };
  const button = (label: string, reserved_ip: string) =>
    i.ownership === "managed" && (
      <Button
        className="mt-1.5"
        busy={asking}
        focusableWhenDisabled
        denied={denied("admin")}
        onClick={() => set(reserved_ip)}
      >
        {label}
      </Button>
    );
  const text = "m-0 text-muted text-sm";
  if (card.fixed) return <p className={text}>{t.address.fixed}</p>;
  if (card.reserved) {
    return (
      <>
        <p className={text}>
          {card.reserved === address ? t.address.reserved(card.name) : t.address.next(card.reserved)}
        </p>
        {button(t.address.release, "")}
      </>
    );
  }
  if (bridge) return <p className={text}>{t.address.router(card.mac ?? "")}</p>;
  return (
    <>
      <p className={text}>{t.address.given}</p>
      {button(t.address.keep, "current")}
    </>
  );
}
