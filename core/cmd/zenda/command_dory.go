package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/migueel15/Zenda/core/internal/dory"
	"github.com/migueel15/Zenda/core/internal/paths"
	"github.com/migueel15/Zenda/core/internal/secrets"
	"github.com/spf13/cobra"
)

func doryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dory",
		Short: "Send quick prompts to the local Dory and read its threads",
	}
	cmd.AddCommand(doryStatusCmd(), doryModelsCmd(), doryProjectsCmd(), dorySendCmd(), doryInterruptCmd(), doryTokenCmd())
	return cmd
}

func newDoryClient() *dory.Client {
	return dory.New(paths.Setting(dory.KeyURL), paths.Secret(secrets.DoryToken))
}

func doryStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Print whether Dory is configured and reachable as JSON",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return writeJSON(cmd, newDoryClient().Status(cmd.Context()))
		},
	}
}

func doryModelsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "models",
		Short: "Print the enabled providers with a session as JSON",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client := newDoryClient()
			if err := requireDoryToken(client); err != nil {
				return err
			}
			providers, err := client.Providers(cmd.Context())
			if err != nil {
				return err
			}
			out := make([]providerOutput, 0, len(providers))
			for _, provider := range dory.Available(providers) {
				name := provider.Name
				if name == "" {
					name = provider.DriverName
				}
				models := make([]modelOutput, 0, len(provider.Models))
				for _, model := range provider.Models {
					efforts := model.Efforts
					if efforts == nil {
						efforts = []string{}
					}
					models = append(models, modelOutput{Slug: model.Slug, Name: model.Name, Efforts: efforts})
				}
				out = append(out, providerOutput{Provider: provider.ID, Name: name, Models: models})
			}
			return writeJSON(cmd, out)
		},
	}
}

type providerOutput struct {
	Provider string        `json:"provider"`
	Name     string        `json:"name"`
	Models   []modelOutput `json:"models"`
}

type modelOutput struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Efforts []string `json:"efforts"`
}

func doryProjectsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "projects",
		Short: "Print the Dory projects as JSON",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client := newDoryClient()
			if err := requireDoryToken(client); err != nil {
				return err
			}
			projects, err := client.Projects(cmd.Context())
			if err != nil {
				return err
			}
			return writeJSON(cmd, projects)
		},
	}
}

func dorySendCmd() *cobra.Command {
	var provider, model, effort, project, thread string
	cmd := &cobra.Command{
		Use:           "send --provider P --model M [--effort E] [--project ID] [--thread ID]",
		Short:         "Send a prompt read from stdin and stream the answer as JSON lines",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt, err := readDoryPrompt(cmd.InOrStdin())
			if err != nil {
				return doryFailure(cmd, err)
			}
			client := newDoryClient()
			if err := requireDoryToken(client); err != nil {
				return doryFailure(cmd, err)
			}

			id := strings.TrimSpace(thread)
			after := 0
			if id == "" {
				provider = firstNonEmpty(provider, paths.Setting(dory.KeyProvider))
				model = firstNonEmpty(model, paths.Setting(dory.KeyModel))
				effort = firstNonEmpty(effort, paths.Setting(dory.KeyEffort))
				project = firstNonEmpty(project, paths.Setting(dory.KeyProject))
				if provider == "" || model == "" {
					return doryFailure(cmd, errors.New("faltan --provider y --model"))
				}
				var projectID *string
				if project = strings.TrimSpace(project); project != "" {
					projectID = &project
				}
				id, err = client.CreateThread(cmd.Context(), dory.CreateThreadRequest{
					ProjectID: projectID,
					Provider:  provider,
					Model:     model,
					Effort:    effort,
					Text:      prompt,
				})
				if err != nil {
					return doryFailure(cmd, err)
				}
				if err := writeDoryEvent(cmd, dory.Event{Type: "thread", ID: id, URL: client.ThreadURL(id)}); err != nil {
					return err
				}
			} else {
				if err := writeDoryEvent(cmd, dory.Event{Type: "thread", ID: id, URL: client.ThreadURL(id)}); err != nil {
					return err
				}
				view, err := client.Thread(cmd.Context(), id)
				if err != nil {
					return doryFailure(cmd, err)
				}
				after = view.Seq
				if err := client.SendMessage(cmd.Context(), id, prompt); err != nil {
					return doryFailure(cmd, err)
				}
			}

			status, err := client.Stream(cmd.Context(), id, after, func(event dory.Event) error {
				return writeDoryEvent(cmd, event)
			})
			if err != nil {
				return doryFailure(cmd, err)
			}
			if err := writeDoryEvent(cmd, dory.Event{Type: "done", Status: status}); err != nil {
				return err
			}
			if status == "failed" {
				return errDoryTurnFailed
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "provider id, such as claude")
	cmd.Flags().StringVar(&model, "model", "", "model slug, such as haiku")
	cmd.Flags().StringVar(&effort, "effort", "", "reasoning effort of the model")
	cmd.Flags().StringVar(&project, "project", "", "project id; empty creates the thread in the scratch folder")
	cmd.Flags().StringVar(&thread, "thread", "", "continue this thread instead of creating one")
	return cmd
}

func doryInterruptCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "interrupt THREAD",
		Short: "Stop the turn running in a thread",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client := newDoryClient()
			if err := requireDoryToken(client); err != nil {
				return err
			}
			if err := client.Interrupt(cmd.Context(), args[0]); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "interrupted")
			return nil
		},
	}
}

func doryTokenCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Manage the Dory API token",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "set",
		Short: "Store a Dory token read from stdin in Secret Service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 64<<10))
			if err != nil {
				return err
			}
			token := strings.TrimSpace(string(raw))
			store := paths.Secrets()
			if err := store.Set(secrets.DoryToken, token); err != nil {
				return err
			}
			if token == "" {
				fmt.Fprintln(cmd.OutOrStdout(), "token eliminado")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "token guardado")
			}
			return nil
		},
	})
	return cmd
}

func requireDoryToken(client *dory.Client) error {
	if client.Token == "" {
		return errors.New("token de Dory no configurado; ejecuta `zenda dory token set`")
	}
	return nil
}

func readDoryPrompt(reader io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, 256<<10))
	if err != nil {
		return "", err
	}
	prompt := strings.TrimSpace(string(raw))
	if prompt == "" {
		return "", errors.New("el prompt está vacío; escríbelo por stdin")
	}
	return prompt, nil
}

func firstNonEmpty(value, fallback string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return strings.TrimSpace(fallback)
}

func writeDoryEvent(cmd *cobra.Command, event dory.Event) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	return encoder.Encode(event)
}

// doryFailure writes the contract error line and returns a silent exit error,
// because the JSON line is already the message the caller reads.
func doryFailure(cmd *cobra.Command, err error) error {
	if writeErr := writeDoryEvent(cmd, dory.Event{Type: "error", Message: err.Error()}); writeErr != nil {
		return writeErr
	}
	return errDoryFailed
}

var (
	errDoryFailed     = errors.New("dory send failed")
	errDoryTurnFailed = errors.New("dory turn failed")
)
