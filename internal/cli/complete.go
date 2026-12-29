package cli

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

const completionTimeout = 2 * time.Second // nobody waits longer after Tab

// completeNames offers instance names (C-06), then nothing.
func completeNames(conn *connection, ownership apiv1.Ownership) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		var kind apiv1.InstanceType
		if len(args) > 0 {
			var err error
			if kind, err = parseKind(args[0]); err != nil || len(args) > 1 {
				return nil, directive
			}
		}
		c, err := conn.open()
		if err != nil {
			return nil, directive
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
		defer cancel()
		resp, err := c.ListInstancesWithResponse(ctx, &apiv1.ListInstancesParams{Type: kind, Ownership: ownership})
		if err != nil || resp.JSON200 == nil {
			return nil, directive
		}
		var out []cobra.Completion
		for _, i := range resp.JSON200.Items {
			out = append(out, cobra.CompletionWithDesc(i.Name, string(i.Type)+", "+string(i.State)))
		}
		return out, directive
	}
}

// completeSeveral goes on after the first name, without those typed already.
func completeSeveral(conn *connection) cobra.CompletionFunc {
	names := completeNames(conn, apiv1.OwnershipManaged)
	return func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
		var kind []string
		if len(args) == 1 && args[0] == groupWord {
			return completers[groupWord](cmd, conn)
		}
		if len(args) > 0 {
			if _, err := parseKind(args[0]); err == nil {
				kind = args[:1]
			}
		}
		out, directive := names(cmd, kind, typed)
		return slices.DeleteFunc(out, func(c cobra.Completion) bool {
			name, _, _ := strings.Cut(c, "\t")
			return slices.Contains(args, name)
		}), directive
	}
}

// completers offer the names of what is not an instance.
var completers = map[string]func(*cobra.Command, *connection) ([]cobra.Completion, cobra.ShellCompDirective){
	entrypointWord: completeEntrypoints, accountWord: completeAccounts, tokenWord: completeTokens,
	networkWord: completeNetworks, bridgeWord: completeBridges, volumeWord: completeVolumes, poolWord: completePools, imageWord: completeImages, registryWord: completeRegistries, scriptWord: completeScripts,
	snapshotWord: completeSnapshots, backupWord: completeBackups, destinationWord: completeDestinations, scheduleWord: completeSchedules, routineWord: completeRoutines, channelWord: completeChannels,
	projectWord: completeProjects, groupWord: completeGroups, secretWord: completeSecrets, forgeWord: completeForges, appWord: completeApps,
	dnsWord: completeDNS, domainWord: completeDomains, subdomainWord: completeSubdomains,
}

// completeAny also offers something else than instances, after its word.
func completeAny(conn *connection, ownership apiv1.Ownership, words ...string) cobra.CompletionFunc {
	names := completeNames(conn, ownership)
	return func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) == 1 && slices.Contains(words, args[0]) {
			return completers[args[0]](cmd, conn)
		}
		out, directive := names(cmd, args, typed)
		if len(args) == 0 {
			for _, word := range words {
				out = append(out, cobra.CompletionWithDesc(word, "then a name"))
			}
		}
		return out, directive
	}
}

func completeEntrypoints(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	c, err := conn.open()
	if err != nil {
		return nil, directive
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	resp, err := c.ListEntrypointsWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil, directive
	}
	var out []cobra.Completion
	for _, e := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(e.Name, listening(e)))
	}
	return out, directive
}

func completeAdd(_ *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	switch len(args) {
	case 0:
		return []cobra.Completion{cobra.CompletionWithDesc("vm", "virtual machine"), cobra.CompletionWithDesc("ctr", "container"), cobra.CompletionWithDesc(entrypointWord, "a port that receives traffic"), cobra.CompletionWithDesc(networkWord, "for VMs or for containers"), cobra.CompletionWithDesc(bridgeWord, "between the local network, the node and its VMs"), cobra.CompletionWithDesc(volumeWord, "for several containers"), cobra.CompletionWithDesc(poolWord, "a directory for disks and volumes"), cobra.CompletionWithDesc(imageWord, "to have it before it is needed"), cobra.CompletionWithDesc(registryWord, "the account of a registry of private images"), cobra.CompletionWithDesc(scriptWord, "for new VMs"), cobra.CompletionWithDesc(groupWord, "to give rules to instances"), cobra.CompletionWithDesc(secretWord, "a value that a group shares, as GROUP/NAME"), cobra.CompletionWithDesc(projectWord, "to gather apps"), cobra.CompletionWithDesc(forgeWord, "an access to private repositories"), cobra.CompletionWithDesc(appWord, "built from a repository"), cobra.CompletionWithDesc(dnsWord, "an access to the provider of domains"), cobra.CompletionWithDesc(domainWord, "whose subdomains VirtualFleet manages"), cobra.CompletionWithDesc(subdomainWord, "a name that leads to this node, or elsewhere"), cobra.CompletionWithDesc(accountWord, "someone who may use the node"), cobra.CompletionWithDesc(tokenWord, "the access of a program"), cobra.CompletionWithDesc(destinationWord, "a directory for the backups"), cobra.CompletionWithDesc(scheduleWord, "backups at fixed times"), cobra.CompletionWithDesc(routineWord, "a script that runs by itself"), cobra.CompletionWithDesc(channelWord, "where the alerts are told")}, directive
	case 1:
		return nil, directive
	}
	if strings.Contains(typed, "=") {
		return nil, cobra.ShellCompDirectiveDefault // perhaps a path
	}
	switch args[0] {
	case entrypointWord:
		return completeSettings(entrySettings), directive | cobra.ShellCompDirectiveNoSpace
	case accountWord:
		return completeSettings(accountSettings), directive | cobra.ShellCompDirectiveNoSpace
	case networkWord:
		return completeSettings(networkSettings), directive | cobra.ShellCompDirectiveNoSpace
	case volumeWord:
		return completeSettings(volumeSettings), directive | cobra.ShellCompDirectiveNoSpace
	case poolWord:
		return completeSettings(poolSettings), directive | cobra.ShellCompDirectiveNoSpace
	case imageWord:
		return completeSettings(imageSettings), directive | cobra.ShellCompDirectiveNoSpace
	case registryWord:
		return completeSettings(registrySettings), directive | cobra.ShellCompDirectiveNoSpace
	case scriptWord:
		return completeSettings(scriptSettings), directive | cobra.ShellCompDirectiveNoSpace
	case groupWord:
		return completeSettings(groupSettings), directive | cobra.ShellCompDirectiveNoSpace
	case secretWord:
		return completeSettings(secretSettings), directive | cobra.ShellCompDirectiveNoSpace
	case projectWord:
		return completeSettings(projectSettings), directive | cobra.ShellCompDirectiveNoSpace
	case forgeWord:
		return completeSettings(forgeSettings), directive | cobra.ShellCompDirectiveNoSpace
	case appWord:
		return completeSettings(slices.Concat(firstSettings, buildSettings)), directive | cobra.ShellCompDirectiveNoSpace
	case dnsWord:
		return completeSettings(dnsSettings), directive | cobra.ShellCompDirectiveNoSpace
	case domainWord:
		return completeSettings(domainSettings), directive | cobra.ShellCompDirectiveNoSpace
	case subdomainWord:
		return completeSettings(subdomainSettings), directive | cobra.ShellCompDirectiveNoSpace
	case destinationWord:
		return completeSettings(destinationSettings), directive | cobra.ShellCompDirectiveNoSpace
	case routineWord:
		return completeSettings(routineSettings), directive | cobra.ShellCompDirectiveNoSpace
	case scheduleWord:
		return completeSettings(scheduleSettings), directive | cobra.ShellCompDirectiveNoSpace
	case channelWord:
		return completeSettings(channelSettings), directive | cobra.ShellCompDirectiveNoSpace
	case tokenWord:
		return completeSettings(tokenSettings), directive | cobra.ShellCompDirectiveNoSpace
	}
	var out []cobra.Completion
	for _, p := range params {
		if p.suits(apiv1.InstanceType(args[0])) {
			out = append(out, cobra.CompletionWithDesc(p.key+"=", p.hint))
		}
	}
	return out, directive | cobra.ShellCompDirectiveNoSpace
}
