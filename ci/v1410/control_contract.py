"""Pure stock receipt and timestamp gate helpers, independent of live lab."""
from datetime import datetime
import re

ADMISSION_ERROR=re.compile(r'POST /api/v1/command/datas/pub: (?:HTTP (?:400|403|404), code (?:100002|201002)|returned code (?:100002|201002))')

def admission_rejected(error):
    return ADMISSION_ERROR.fullmatch(str(error)) is not None

def current_stamp(ts):
    if not isinstance(ts,str) or not re.fullmatch(r'\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)',ts):
        raise AssertionError('invalid native current timestamp')
    dt=datetime.fromisoformat(ts.replace('Z','+00:00'))
    assert dt.tzinfo is not None
    return dt.timestamp()

def negative_receipt(r,mid,did,allow_timeout=False):
    assert r['message_id']==mid and r['device_id']==did
    state=r['status']
    if state=='device_reported_success':raise AssertionError('negative command reported success')
    if state=='device_reported_failure':return 'device-refusal'
    # Exact stock CE v1.4.9 durable StateFailed + row.LastError.
    if allow_timeout and state=='failed' and r.get('error_message')=='device acknowledgement timed out':
        return 'ack-timeout-no-write-not-permission-denial'
    if state in ('failed','expired','fenced','publish_failed','timeout','device_failed'):raise AssertionError('unexpected negative terminal receipt')
    return False

def deleted_admission_result(result):
    # CE v1.4.9 command_data.go loads the exact deleted UUID, DAL query.First()
    # wraps gorm ErrRecordNotFound; response middleware maps that exact error.
    return isinstance(result,dict) and result.get('code')==100000 and result.get('message')=='failed to load device from database: record not found'
