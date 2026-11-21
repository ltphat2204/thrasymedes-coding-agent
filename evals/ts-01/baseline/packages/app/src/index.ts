import { formatTotal } from '@ts-01/facade';
import { formatTotal as renderTotal } from '@ts-01/facade';

export const cartTotal = formatTotal(1299);
export const invoiceTotal = renderTotal(499);
export const auditLabel = 'formatTotal';
