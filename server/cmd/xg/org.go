package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func orgCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "list":
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/orgs", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		if len(args) != 2 {
			return errUsage
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/orgs/"+strings.TrimSpace(args[1]), nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "create":
		fs := flag.NewFlagSet("xg org create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		display := fs.String("display-name", "", "nome de exibição")
		if fs.Parse(reorderFlagArgs(args[1:], "display-name")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		slug := strings.TrimSpace(pos[0])
		name := strings.TrimSpace(*display)
		if name == "" {
			name = slug
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodPost, "/orgs", map[string]string{
			"slug": slug, "name": name,
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "delete":
		fs := flag.NewFlagSet("xg org delete", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		yes := fs.Bool("yes", false, "confirma sem prompt")
		if fs.Parse(reorderFlagArgs(args[1:], "yes")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		slug := strings.TrimSpace(pos[0])
		if !*yes {
			return fmt.Errorf("confirme com --yes (apaga org %s)", slug)
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		return c.request(http.MethodDelete, "/orgs/"+slug, map[string]string{"confirm": slug}, nil)
	case "member":
		if len(args) < 2 {
			return errUsage
		}
		return orgMemberCommand(args[1:])
	default:
		return errUsage
	}
}

func orgMemberCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	action := args[0]
	switch action {
	case "list":
		if len(args) != 2 {
			return errUsage
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/orgs/"+strings.TrimSpace(args[1])+"/members", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "add":
		fs := flag.NewFlagSet("xg org member add", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		role := fs.String("role", "member", "owner|admin|member")
		if fs.Parse(reorderFlagArgs(args[1:], "role")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 2 {
			return errUsage
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodPost, "/orgs/"+strings.TrimSpace(pos[0])+"/members", map[string]string{
			"username": strings.TrimSpace(pos[1]),
			"role":     strings.TrimSpace(*role),
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "remove":
		if len(args) != 3 {
			return errUsage
		}
		org := strings.TrimSpace(args[1])
		userRef := strings.TrimSpace(args[2])
		userID, err := strconv.ParseUint(userRef, 10, 64)
		if err != nil || userID == 0 {
			return fmt.Errorf("user deve ser user_id numérico")
		}
		c, errClient := newClient()
		if errClient != nil {
			return errClient
		}
		return c.request(http.MethodDelete, fmt.Sprintf("/orgs/%s/members/%d", org, userID), nil, nil)
	default:
		return errUsage
	}
}
