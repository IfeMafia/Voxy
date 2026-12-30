/**
 * Upload an image file to Cloudinary via backend /api/v1/upload
 * (IFE-59: uses the central API base + token helper instead of a
 * hardcoded '/api/v1' URL and a raw localStorage read.)
 * @param {File|Blob} file
 * @param {string} [folder='products']
 * @returns {Promise<{ url: string, publicId: string, format: string, width: number, height: number, bytes: number }>}
 */
import { buildApiUrl, ApiError } from "./index";
import { authHeader, clearAuthToken } from "../auth-token";

export async function uploadImage(file, folder = 'products') {
  const formData = new FormData();
  formData.append('file', file);
  if (folder) {
    formData.append('folder', folder);
  }

  let res;
  try {
    res = await fetch(buildApiUrl('/upload'), {
      method: 'POST',
      headers: {
        ...authHeader(),
      },
      credentials: 'include',
      body: formData,
    });
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', 'Network error. Please check your internet connection and try again.');
  }

  let json;
  try {
    json = await res.json();
  } catch {
    throw new ApiError(res.status, 'INVALID_RESPONSE', `Invalid response from server (${res.status})`);
  }

  if (res.status === 401) {
    clearAuthToken();
    throw new ApiError(401, json?.error?.code || 'UNAUTHORIZED', json?.error?.message || json?.error || 'Your session has expired. Please sign in again.');
  }

  if (!res.ok || !json.success) {
    throw new ApiError(res.status, json?.error?.code || null, json?.error?.message || json?.error || 'Failed to upload image');
  }

  return json.data;
}
