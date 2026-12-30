import { apiFetch } from "./index.js";

export async function uploadImage(file, folder = "products") {
  const formData = new FormData();
  formData.append("file", file);
  if (folder) formData.append("folder", folder);

  return apiFetch("/upload", { method: "POST", body: formData });
}
