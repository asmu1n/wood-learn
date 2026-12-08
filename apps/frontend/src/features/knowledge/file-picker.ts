import Taro from '@tarojs/taro';

interface PickedFile {
    path: string;
    name: string;
    size: number;
    release?: () => void;
}

const extensions = ['txt', 'md', 'docx', 'pdf'];

function chooseBrowserFile(): Promise<PickedFile | undefined> {
    return new Promise((resolve) => {
        const input = document.createElement('input');
        input.type = 'file';
        input.accept = extensions.map((extension) => `.${extension}`).join(',');
        input.hidden = true;
        function finish(file?: File) {
            input.remove();
            if (!file) {
                resolve(undefined);
                return;
            }
            const path = URL.createObjectURL(file);
            resolve({ path, name: file.name, size: file.size, release: () => URL.revokeObjectURL(path) });
        }
        input.addEventListener('change', () => finish(input.files?.[0]), { once: true });
        input.addEventListener('cancel', () => finish(), { once: true });
        document.body.appendChild(input);
        input.click();
    });
}

export async function chooseDocument(): Promise<PickedFile | undefined> {
    if (process.env.TARO_ENV === 'h5') {
        return chooseBrowserFile();
    }
    try {
        const { tempFiles } = await Taro.chooseMessageFile({ count: 1, type: 'file', extension: extensions });
        return tempFiles[0];
    } catch (error) {
        if (error && typeof error === 'object' && 'errMsg' in error && typeof error.errMsg === 'string' && /cancel/i.test(error.errMsg)) {
            return;
        }
        throw new Error('无法打开文件选择，请重试');
    }
}

export function validateDocument(file: PickedFile) {
    const extension = file.name.split('.').pop()?.toLowerCase();
    if (!extension || !file.name.includes('.') || !extensions.includes(extension)) {
        throw new Error('请选择 TXT、Markdown、DOCX 或 PDF 文件');
    }
    if (file.size <= 0 || file.size > 10 * 1024 * 1024) {
        throw new Error('文档大小必须大于 0 且不超过 10 MiB');
    }
}
