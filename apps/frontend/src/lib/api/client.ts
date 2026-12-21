import Taro from '@tarojs/taro';

import { ApiError, assertHTTPResponse, readAPIResponse, readHealthResponse } from './response';

type APIPath = `/api/${string}`;

interface TransportOptions {
    token?: string;
    timeout?: number;
}

interface RequestOptions extends TransportOptions {
    method?: Taro.request.Option['method'];
    data?: Record<string, unknown>;
    headers?: Readonly<Record<string, string>>;
}

interface UploadOptions extends TransportOptions {
    filePath: string;
    fileName?: string;
    formData?: Record<string, string>;
}

function endpoint(path: APIPath | '/health'): string {
    if (!/^\/(?:api\/|health$)/.test(path) || /[\\\s]/.test(path)) {
        throw new TypeError('Expected a backend API path');
    }
    return `${API_ORIGIN}${path}`;
}

function authHeader(token?: string): Record<string, string> {
    return token ? { Authorization: `Bearer ${token}` } : {};
}

async function send<T>(operation: () => Promise<T>): Promise<T> {
    try {
        return await operation();
    } catch {
        throw new ApiError('network', '无法连接服务，请检查网络后重试');
    }
}

export async function request<T>(path: APIPath, options: RequestOptions = {}): Promise<T> {
    const url = endpoint(path);
    const response = await send(() =>
        Taro.request<unknown>({
            url,
            method: options.method ?? 'GET',
            data: options.data,
            timeout: options.timeout ?? 15000,
            header: { 'Content-Type': 'application/json', ...options.headers, ...authHeader(options.token) }
        })
    );
    return readAPIResponse<T>(response);
}

export async function upload<T>(path: APIPath, options: UploadOptions): Promise<T> {
    const url = endpoint(path);
    const response = await send(() =>
        Taro.uploadFile({
            url,
            filePath: options.filePath,
            fileName: options.fileName,
            formData: options.formData,
            name: 'file',
            timeout: options.timeout ?? 60000,
            withCredentials: false,
            header: authHeader(options.token)
        })
    );
    return readAPIResponse<T>(response);
}

export async function download(path: APIPath, options: TransportOptions = {}): Promise<string> {
    const url = endpoint(path);
    const response = await send(() =>
        Taro.downloadFile({
            url,
            timeout: options.timeout ?? 30000,
            withCredentials: false,
            header: authHeader(options.token)
        })
    );
    try {
        assertHTTPResponse(response);
    } catch (error) {
        releaseDownload(response.tempFilePath);
        throw error;
    }
    if (!response.tempFilePath) {
        throw new ApiError('protocol', '文件下载未返回本地路径');
    }
    return response.tempFilePath;
}

export function releaseDownload(path?: string): void {
    if (process.env.TARO_ENV === 'h5' && path?.startsWith('blob:')) {
        URL.revokeObjectURL(path);
    }
}

export async function checkBackendHealth(): Promise<void> {
    const url = endpoint('/health');
    const response = await send(() => Taro.request<unknown>({ url, timeout: 5000, header: { Accept: 'application/json' } }));
    readHealthResponse(response);
}
