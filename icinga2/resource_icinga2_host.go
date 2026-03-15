package icinga2

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hashicorp/terraform/helper/schema"
	"github.com/lrsmith/go-icinga2-api/iapi"
)

func resourceIcinga2Host() *schema.Resource {

	return &schema.Resource{
		Create: resourceIcinga2HostCreate,
		Exists: resourceIcinga2HostExists,
		Read:   resourceIcinga2HostRead,
		Delete: resourceIcinga2HostDelete,
		Importer: &schema.ResourceImporter{
			State: resourceIcinga2HostImport,
		},
		Schema: map[string]*schema.Schema{
			"hostname": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Hostname",
				ForceNew:    true,
			},
			"address": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"check_command": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"groups": {
				Type:     schema.TypeList,
				Optional: true,
				ForceNew: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"vars": {
				Type:     schema.TypeMap,
				Optional: true,
				ForceNew: true,
			},
			"templates": {
				Type:     schema.TypeList,
				Optional: true,
				ForceNew: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"zone": {
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"initial_downtime_duration": {
				Type:        schema.TypeInt,
				Optional:    true,
				Description: "Duration in seconds of the downtime to schedule at host creation",
				ForceNew:    true,
			},
		},
	}
}

type DowntimeRequest struct {
	Author      string `json:"author"`
	Comment     string `json:"comment"`
	StartTime   int    `json:"start_time"`
	EndTime     int    `json:"end_time"`
	Fixed       bool   `json:"fixed"`
	AllServices bool   `json:"all_services"`
	Type        string `json:"type"`
	Filter      string `json:"filter"`
}

func resourceIcinga2HostCreate(d *schema.ResourceData, meta interface{}) error {

	client := meta.(*iapi.Server)

	hostname := d.Get("hostname").(string)
	address := d.Get("address").(string)
	checkCommand := d.Get("check_command").(string)
	zone := d.Get("zone").(string)
	vars := make(map[string]interface{})
	downtimeDuration := d.Get("initial_downtime_duration").(int)

	iterator := d.Get("vars").(map[string]interface{})
	for key, value := range iterator {
		if json.Valid([]byte(value.(string))) {
			decoded_var := make(map[string]interface{})
			err := json.Unmarshal([]byte(value.(string)), &decoded_var)
			if err == nil {
				vars[key] = decoded_var
			} else {
				vars[key] = value
			}
		} else {
			vars[key] = value
		}
	}

	groups := make([]string, len(d.Get("groups").([]interface{})))
	for i, v := range d.Get("groups").([]interface{}) {
		groups[i] = v.(string)
	}

	templates := make([]string, len(d.Get("templates").([]interface{})))
	for i, v := range d.Get("templates").([]interface{}) {
		templates[i] = v.(string)
	}

	// Call CreateHost with normalized data
	hosts, err := client.CreateHost(hostname, address, checkCommand, vars, templates, groups, zone)
	if err != nil {
		return err
	}

	found := false
	for _, host := range hosts {
		if host.Name == hostname {
			d.SetId(hostname)
			found = true
		}
	}

	if downtimeDuration > 0 {
		payload := DowntimeRequest{
			Author:      "terraform-provider-icinga2",
			Comment:     "Initial downtime",
			StartTime:   int(time.Now().Unix()),
			EndTime:     int(time.Now().Unix()) + downtimeDuration,
			Fixed:       true,
			AllServices: true,
			Type:        "Host",
			Filter:      fmt.Sprintf("host.name==\"%s\"", hostname),
		}

		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("Failed to marshal downtime payload: %v", err)
		}

		r, err := client.NewAPIRequest("POST", "/actions/schedule-downtime", payloadJSON)
		if err != nil {
			return fmt.Errorf("Failed to create initial downtime: %v", err)
		}
		if r.Code != 200 {
			return fmt.Errorf("Failed to create initial downtime: %v", r)
		}
	}

	if !found {
		return fmt.Errorf("Failed to Create Host %s : %s", hostname, err)
	}

	return nil
}

func resourceIcinga2HostExists(d *schema.ResourceData, meta interface{}) (bool, error) {
	client := meta.(*iapi.Server)
	hostname := d.Get("hostname").(string)

	hosts, err := client.GetHost(hostname)
	if err != nil {
		return false, err
	}

	for _, host := range hosts {
		if host.Name == hostname {
			return true, nil
		}
	}

	return false, nil
}

func resourceIcinga2HostRead(d *schema.ResourceData, meta interface{}) error {

	client := meta.(*iapi.Server)

	hostname := d.Get("hostname").(string)

	hosts, err := client.GetHost(hostname)
	if err != nil {
		return err
	}

	for _, host := range hosts {
		if host.Name == hostname {
			d.SetId(hostname)
			d.Set("hostname", host.Name)
			d.Set("address", host.Attrs.Address)
			d.Set("check_command", host.Attrs.CheckCommand)
			d.Set("vars", host.Attrs.Vars)
		}
	}

	return nil
}

func resourceIcinga2HostDelete(d *schema.ResourceData, meta interface{}) error {

	client := meta.(*iapi.Server)
	hostname := d.Get("hostname").(string)

	err := client.DeleteHost(hostname)
	if err != nil {
		return fmt.Errorf("Failed to Delete Host %s : %s", hostname, err)
	}

	return nil

}

func resourceIcinga2HostImport(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	d.Set("hostname", d.Id())
	err := resourceIcinga2HostRead(d, meta)

	return []*schema.ResourceData{d}, err
}
