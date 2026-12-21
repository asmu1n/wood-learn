type ErrorKind = 'network' | 'http' | 'business' | 'protocol';

interface ErrorDetails {
    status?: number;
    code?: number;
    requestId?: string;
}

export class ApiError extends Error {
    readonly kind: ErrorKind;
    readonly status?: number;
    readonly code?: number;
    readonly requestId?: string;

    constructor(kind: ErrorKind, message: string, details: ErrorDetails = {}) {
        super(message);
        this.name = 'ApiError';
        this.kind = kind;
        this.status = details.status;
        this.code = details.code;
        this.requestId = details.requestId;
    }
}

interface Envelope {
    code: number;
    data: unknown;
    message: string;
}

export interface TransportResponse {
    statusCode: number;
    header?: Record<string, unknown>;
}

export interface DataResponse extends TransportResponse {
    data: unknown;
}

function parseEnvelope(data: unknown): Envelope | undefined {
    let value = data;
    if (typeof data === 'string') {
        try {
            value = JSON.parse(data);
        } catch {
            return undefined;
        }
    }

    if (
        typeof value !== 'object' ||
        value === null ||
        !('code' in value) ||
        typeof value.code !== 'number' ||
        !Number.isInteger(value.code) ||
        !('message' in value) ||
        typeof value.message !== 'string' ||
        !('data' in value)
    ) {
        return undefined;
    }
    return { code: value.code, message: value.message, data: value.data };
}

export function responseDetails(response: TransportResponse): ErrorDetails {
    const requestID = Object.entries(response.header ?? {}).find(([key]) => key.toLowerCase() === 'x-request-id')?.[1];
    return {
        status: response.statusCode,
        requestId: typeof requestID === 'string' ? requestID : undefined
    };
}

export function assertHTTPResponse(response: TransportResponse, envelope?: Envelope): void {
    if (response.statusCode < 200 || response.statusCode >= 300) {
        throw new ApiError('http', envelope?.message || `请求失败（HTTP ${response.statusCode}）`, {
            ...responseDetails(response),
            code: envelope?.code
        });
    }
}

export function readAPIResponse<T>(response: DataResponse): T {
    const envelope = parseEnvelope(response.data);
    assertHTTPResponse(response, envelope);

    if (!envelope) {
        throw new ApiError('protocol', '服务返回了无法识别的数据', responseDetails(response));
    }
    if (envelope.code !== 0) {
        throw new ApiError('business', envelope.message || '请求处理失败', {
            ...responseDetails(response),
            code: envelope.code
        });
    }
    return envelope.data as T;
}

export function readHealthResponse(response: DataResponse): void {
    assertHTTPResponse(response);
    const body = response.data;
    if (typeof body !== 'object' || body === null || !('status' in body) || body.status !== 'ok') {
        throw new ApiError('protocol', '健康检查返回了无法识别的数据', responseDetails(response));
    }
}
