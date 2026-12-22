import { PageLayout } from '@/components/page_layout';
import { DocumentLibrary } from '@/features/knowledge/document_library';

import './index.css';

export default function KnowledgePage() {
    return (
        <PageLayout header="LIBRARY / 知识库">
            <DocumentLibrary />
        </PageLayout>
    );
}
