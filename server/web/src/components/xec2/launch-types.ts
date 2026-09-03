/** Payload for POST /v1/xec2/instances — shared by launch page and legacy dialog. */
export type LaunchInstancePayload = {
  name: string
  plan_name: string
  os_type: string
  hostname?: string
  image_id?: string
  user_data?: string
  ssh_key_id?: number
}
