#!/usr/bin/env python3
"""Offline CloudFormation safeguards and synthetic policy cases; no AWS access.

This implements only the small policy-condition subset used by this template.
It is not AWS policy simulation, service schema validation or cloud acceptance.
"""
import argparse
import copy
import fnmatch
import json
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
TEMPLATE = ROOT / 'deploy/aws-vault.template.json'
SYNTHETIC = {
    'BucketName': 'synthetic-auditproof-vault', 'Prefix': 'synthetic/commitments',
    'MinRetentionDays': '2', 'DefaultRetentionDays': '3', 'MaxRetentionDays': '5',
    'PublisherRoleName': 'synthetic-publisher', 'VerifierRoleName': 'synthetic-verifier',
    'PublisherTrustedRoleARN': 'arn:aws:iam::111122223333:role/synthetic-signing-host',
    'VerifierTrustedRoleARN': 'arn:aws:iam::444455556666:role/synthetic-verification-host',
    'VaultAdministratorRoleARN': 'arn:aws:iam::123456789012:role/synthetic-vault-admin',
    'PublisherExternalID': 'synthetic-publisher-context',
    'VerifierExternalID': 'synthetic-verifier-context',
}
PSEUDO = {'AWS::AccountId': '123456789012', 'AWS::Region': 'us-east-1'}


def unique_pairs(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError('duplicate JSON key: ' + key)
        result[key] = value
    return result


def load(path):
    return json.loads(pathlib.Path(path).read_text(), object_pairs_hook=unique_pairs)


def check_parameters(template, values):
    """Validate complete owner-supplied CFN parameter values, including numbers."""
    definitions = template['Parameters']
    if set(values) != set(definitions):
        raise ValueError('all template parameters required exactly once')
    for name, spec in definitions.items():
        value = str(values[name])
        if spec['Type'] == 'Number':
            if not re.fullmatch(r'[1-9][0-9]*', value):
                raise ValueError(name + ': positive whole-day value required')
            number = int(value)
            if not spec['MinValue'] <= number <= spec['MaxValue']:
                raise ValueError(name + ': number out of bounds')
        else:
            if 'AllowedPattern' in spec and not re.fullmatch(spec['AllowedPattern'], value):
                raise ValueError(name + ': invalid shape')
            if not spec.get('MinLength', 0) <= len(value) <= spec.get('MaxLength', 4096):
                raise ValueError(name + ': invalid length')
    if not int(values['MinRetentionDays']) <= int(values['DefaultRetentionDays']) <= int(values['MaxRetentionDays']):
        raise ValueError('require MinRetentionDays <= DefaultRetentionDays <= MaxRetentionDays')
    for left, right in [('PublisherRoleName', 'VerifierRoleName'),
                        ('PublisherTrustedRoleARN', 'VerifierTrustedRoleARN'),
                        ('PublisherTrustedRoleARN', 'VaultAdministratorRoleARN'),
                        ('VerifierTrustedRoleARN', 'VaultAdministratorRoleARN')]:
        if values[left] == values[right]:
            raise ValueError('role separation required: ' + left + '/' + right)


def resolve(value, parameters=SYNTHETIC):
    refs = dict(PSEUDO, **parameters)
    refs.update({'VaultBucket': parameters['BucketName'],
                 'PublisherRole': parameters['PublisherRoleName'],
                 'VerifierRole': parameters['VerifierRoleName']})
    attrs = {
        'VaultBucket.Arn': 'arn:aws:s3:::' + parameters['BucketName'],
        'VaultKey.Arn': 'arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001',
        'PublisherRole.Arn': 'arn:aws:iam::123456789012:role/' + parameters['PublisherRoleName'],
        'VerifierRole.Arn': 'arn:aws:iam::123456789012:role/' + parameters['VerifierRoleName'],
    }
    if isinstance(value, list):
        return [resolve(x, parameters) for x in value]
    if isinstance(value, dict):
        if set(value) == {'Ref'}:
            return refs[value['Ref']]
        if set(value) == {'Fn::GetAtt'}:
            return attrs['.'.join(value['Fn::GetAtt'])]
        if set(value) == {'Fn::Sub'}:
            return re.sub(r'\$\{([^}]+)\}', lambda match: str(refs.get(match[1], attrs.get(match[1], 'UNRESOLVED'))), value['Fn::Sub'])
        return {k: resolve(v, parameters) for k, v in value.items()}
    return value


def items(value):
    return value if isinstance(value, list) else [value]


def conditions_match(conditions, context):
    for operator, mapping in conditions.items():
        for key, expected in mapping.items():
            actual = context.get(key)
            if operator == 'Null':
                matches = (actual is None) == (expected == 'true')
            elif operator in ('StringEquals', 'ArnEquals', 'Bool'):
                matches = actual is not None and str(actual) in [str(x) for x in items(expected)]
            elif operator == 'StringNotEquals':
                matches = actual is None or str(actual) not in [str(x) for x in items(expected)]
            elif operator == 'StringLike':
                matches = actual is not None and any(fnmatch.fnmatchcase(str(actual), x) for x in items(expected))
            elif operator.startswith('Numeric'):
                if actual is None:
                    matches = False
                else:
                    a, e = float(actual), float(expected)
                    matches = {'NumericLessThan': a < e, 'NumericGreaterThan': a > e,
                               'NumericLessThanEquals': a <= e, 'NumericGreaterThanEquals': a >= e}[operator]
            else:
                raise AssertionError('unsupported test operator: ' + operator)
            if not matches:
                return False
    return True


def permitted(statements, action, resource, principal, context):
    """Only the template's exact IAM subset; deny overrides this model's allows."""
    allows = False
    for statement in statements:
        if not any(fnmatch.fnmatchcase(action, x) for x in items(statement.get('Action', []))):
            continue
        if not any(fnmatch.fnmatchcase(resource, x) for x in items(statement['Resource'])):
            continue
        who = statement.get('Principal', '*')
        if who != '*' and principal not in items(who['AWS']):
            continue
        if not conditions_match(statement.get('Condition', {}), context):
            continue
        if statement['Effect'] == 'Deny':
            return False
        allows = True
    return allows


class TemplateChecks(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.template = load(TEMPLATE)
        check_parameters(cls.template, SYNTHETIC)
        cls.resources = resolve(cls.template['Resources'])
        cls.bucket_arn = 'arn:aws:s3:::' + SYNTHETIC['BucketName']
        cls.object_arn = cls.bucket_arn + '/' + SYNTHETIC['Prefix'] + '/v1/dGVuYW50LWE/state/00000000000000000001.json'
        cls.publisher = 'arn:aws:iam::123456789012:role/' + SYNTHETIC['PublisherRoleName']
        cls.verifier = 'arn:aws:iam::123456789012:role/' + SYNTHETIC['VerifierRoleName']
        cls.key = cls.resources['VaultBucket']['Properties']['BucketEncryption']['ServerSideEncryptionConfiguration'][0]['ServerSideEncryptionByDefault']['KMSMasterKeyID']
        cls.bucket_statements = cls.resources['VaultBucketPolicy']['Properties']['PolicyDocument']['Statement']

    def policies(self, role):
        return self.resources[role + 'Permissions']['Properties']['PolicyDocument']['Statement'] + self.bucket_statements

    def context(self, principal=None):
        return {'aws:PrincipalArn': principal or self.publisher, 'aws:SecureTransport': 'true',
                's3:if-none-match': '*', 's3:x-amz-server-side-encryption': 'aws:kms',
                's3:x-amz-server-side-encryption-aws-kms-key-id': self.key,
                's3:object-lock-mode': 'COMPLIANCE',
                's3:object-lock-retain-until-date': '2030-01-01T00:00:00Z',
                's3:object-lock-remaining-retention-days': '3'}

    def test_retention_has_no_defaults_and_owner_bounds(self):
        for spec in self.template['Parameters'].values():
            self.assertNotIn('Default', spec)
        for replacement in [{'MinRetentionDays': '4'}, {'MaxRetentionDays': '2'},
                            {'DefaultRetentionDays': '0'}, {'MaxRetentionDays': '36501'},
                            {'DefaultRetentionDays': '2.5'}, {'Prefix': '../escape'},
                            {'BucketName': '192.0.2.1'}, {'Prefix': '*/escape'},
                            {'PublisherTrustedRoleARN': 'arn:aws:iam::111122223333:root'},
                            {'PublisherRoleName': SYNTHETIC['VerifierRoleName']}]:
            with self.subTest(replacement=replacement), self.assertRaises(ValueError):
                check_parameters(self.template, dict(SYNTHETIC, **replacement))

    def test_bucket_and_kms_safeguards(self):
        for name in ['VaultBucket', 'VaultKey']:
            for attribute in ['DeletionPolicy', 'UpdateReplacePolicy']:
                self.assertEqual(self.resources[name][attribute], 'Retain')
        bucket = self.resources['VaultBucket']['Properties']
        self.assertEqual(bucket['VersioningConfiguration']['Status'], 'Enabled')
        self.assertTrue(bucket['ObjectLockEnabled'])
        self.assertEqual(bucket['ObjectLockConfiguration']['Rule']['DefaultRetention'], {'Mode': 'COMPLIANCE', 'Days': '3'})
        self.assertEqual(bucket['OwnershipControls']['Rules'], [{'ObjectOwnership': 'BucketOwnerEnforced'}])
        self.assertEqual(set(bucket['PublicAccessBlockConfiguration'].values()), {True})
        self.assertEqual(len(bucket['PublicAccessBlockConfiguration']), 4)
        self.assertNotIn('LifecycleConfiguration', bucket)
        self.assertFalse(bucket['BucketEncryption']['ServerSideEncryptionConfiguration'][0]['BucketKeyEnabled'])
        self.assertTrue(self.resources['VaultKey']['Properties']['EnableKeyRotation'])
        self.assertFalse(self.resources['VaultKey']['Properties']['BypassPolicyLockoutSafetyCheck'])

    def test_role_trust_and_no_circular_resource_dependencies(self):
        for role in ['Publisher', 'Verifier']:
            statement = self.resources[role + 'Role']['Properties']['AssumeRolePolicyDocument']['Statement']
            self.assertEqual(len(statement), 1)
            self.assertEqual(statement[0]['Action'], 'sts:AssumeRole')
            self.assertEqual(statement[0]['Principal']['AWS'], SYNTHETIC[role + 'TrustedRoleARN'])
            self.assertEqual(statement[0]['Condition']['StringEquals']['sts:ExternalId'], SYNTHETIC[role + 'ExternalID'])
            self.assertNotIn('Policies', self.template['Resources'][role + 'Role']['Properties'])
        self.assertEqual(len(self.template['Rules']), 4)
        resources = self.template['Resources']
        def dependencies(value):
            found = set()
            if isinstance(value, dict):
                if 'Ref' in value and value['Ref'] in resources:
                    found.add(value['Ref'])
                if 'Fn::GetAtt' in value:
                    found.add(value['Fn::GetAtt'][0])
                for child in value.values():
                    found.update(dependencies(child))
            elif isinstance(value, list):
                for child in value:
                    found.update(dependencies(child))
            return found
        graph = {name: dependencies(resource) for name, resource in resources.items()}
        def visit(name, path):
            self.assertNotIn(name, path, 'circular CFN resource dependency')
            for child in graph[name]:
                visit(child, path + [name])
        for name in graph:
            visit(name, [])

    def test_policy_resource_action_and_condition_applicability(self):
        preflight = {'s3:GetBucketVersioning', 's3:GetBucketObjectLockConfiguration',
                     's3:GetBucketPublicAccessBlock', 's3:GetBucketOwnershipControls', 's3:GetEncryptionConfiguration'}
        for role in ['Publisher', 'Verifier']:
            for statement in self.resources[role + 'Permissions']['Properties']['PolicyDocument']['Statement']:
                for action in items(statement['Action']):
                    self.assertNotIn('*', action)
                    if action in preflight:
                        self.assertEqual(statement['Resource'], self.bucket_arn)
                    elif action.startswith('s3:'):
                        self.assertEqual(statement['Resource'], self.bucket_arn + '/' + SYNTHETIC['Prefix'] + '/v1/*')
                    elif action.startswith('kms:'):
                        self.assertEqual(statement['Resource'], self.key)
        for statement in self.bucket_statements:
            actions = items(statement['Action'])
            for mapping in statement.get('Condition', {}).values():
                if 's3:if-none-match' in mapping:
                    self.assertEqual(actions, ['s3:PutObject'])
                if 's3:object-lock-remaining-retention-days' in mapping:
                    self.assertEqual(set(actions), {'s3:PutObject', 's3:PutObjectRetention'})
        retention = next(s for s in self.policies('Publisher') if s.get('Sid') == 'BoundedComplianceRetentionPermission')
        self.assertNotIn('s3:if-none-match', json.dumps(retention))
        self.assertNotIn('s3:ObjectCreationOperation', json.dumps(retention))

    def test_synthetic_upload_and_negative_headers(self):
        statements = self.policies('Publisher')
        self.assertTrue(permitted(statements, 's3:PutObject', self.object_arn, self.publisher, self.context()))
        mutations = [('s3:if-none-match', None), ('s3:if-none-match', 'other'),
                     ('s3:x-amz-server-side-encryption', None), ('s3:x-amz-server-side-encryption', 'AES256'),
                     ('s3:x-amz-server-side-encryption-aws-kms-key-id', None), ('s3:x-amz-server-side-encryption-aws-kms-key-id', 'alias/other'),
                     ('s3:object-lock-mode', None), ('s3:object-lock-mode', 'GOVERNANCE'),
                     ('s3:object-lock-retain-until-date', None), ('s3:object-lock-remaining-retention-days', None),
                     ('s3:object-lock-remaining-retention-days', '1'), ('s3:object-lock-remaining-retention-days', '6'),
                     ('s3:object-lock-event-hold', 'ON'), ('aws:SecureTransport', 'false')]
        for key, value in mutations:
            context = self.context()
            if value is None:
                context.pop(key)
            else:
                context[key] = value
            with self.subTest(key=key, value=value):
                self.assertFalse(permitted(statements, 's3:PutObject', self.object_arn, self.publisher, context))
        self.assertFalse(permitted(statements, 's3:PutObject', self.bucket_arn + '/other/key', self.publisher, self.context()))
        # The shared PutObjectRetention permission intentionally permits bounded
        # COMPLIANCE extensions too; S3 itself supplies no-shortening semantics.
        context = self.context()
        context.pop('s3:if-none-match')
        self.assertTrue(permitted(statements, 's3:PutObjectRetention', self.object_arn, self.publisher, context))

    def test_verifier_readonly_and_runtime_administration_denials(self):
        for role, principal in [('Publisher', self.publisher), ('Verifier', self.verifier)]:
            statements, context = self.policies(role), self.context(principal)
            for action in ['s3:GetObjectVersion', 's3:GetObjectRetention']:
                self.assertTrue(permitted(statements, action, self.object_arn, principal, context))
            for action in ['s3:DeleteObject', 's3:DeleteObjectVersion', 's3:BypassGovernanceRetention', 's3:PutObjectLegalHold']:
                # Include a synthetic accidental grant to prove explicit deny wins.
                broad = statements + [{'Effect': 'Allow', 'Action': action, 'Resource': self.object_arn}]
                self.assertFalse(permitted(broad, action, self.object_arn, principal, context))
            for action in ['s3:PutBucketPolicy', 's3:PutBucketObjectLockConfiguration', 's3:PutLifecycleConfiguration']:
                broad = statements + [{'Effect': 'Allow', 'Action': action, 'Resource': self.bucket_arn}]
                self.assertFalse(permitted(broad, action, self.bucket_arn, principal, context))
        verifier = self.policies('Verifier')
        for action in ['s3:GetObject', 's3:PutObject', 's3:PutObjectRetention', 's3:ListBucket', 's3:ListBucketVersions']:
            self.assertFalse(permitted(verifier, action, self.object_arn, self.verifier, self.context(self.verifier)))

    def test_kms_context_via_service_and_no_admin_grants(self):
        for role in ['Publisher', 'Verifier']:
            statement = next(s for s in self.resources[role + 'Permissions']['Properties']['PolicyDocument']['Statement'] if s['Sid'] == 'S3ChecksumAndEnvelopeCryptography')
            self.assertEqual(set(statement['Action']), {'kms:GenerateDataKey', 'kms:Decrypt'})
            good = {'kms:ViaService': 's3.us-east-1.amazonaws.com', 'kms:CallerAccount': '123456789012', 'kms:EncryptionContext:aws:s3:arn': self.object_arn}
            self.assertTrue(conditions_match(statement['Condition'], good))
            for key, value in [('kms:ViaService', None), ('kms:ViaService', 'ec2.us-east-1.amazonaws.com'), ('kms:CallerAccount', '000000000000'), ('kms:EncryptionContext:aws:s3:arn', self.bucket_arn), ('kms:EncryptionContext:aws:s3:arn', self.bucket_arn + '/other/key')]:
                bad = dict(good)
                if value is None:
                    bad.pop(key)
                else:
                    bad[key] = value
                self.assertFalse(conditions_match(statement['Condition'], bad))
        key_policy = self.resources['VaultKey']['Properties']['KeyPolicy']['Statement']
        runtime = next(s for s in key_policy if s['Sid'] == 'RuntimeS3EnvelopeCryptographyOnly')
        self.assertEqual(set(runtime['Principal']['AWS']), {self.publisher, self.verifier})
        self.assertEqual(set(runtime['Action']), {'kms:GenerateDataKey', 'kms:Decrypt'})
        deny = next(s for s in key_policy if s['Sid'] == 'DenyRuntimeKeyAdministration')
        self.assertEqual(set(deny['NotAction']), {'kms:GenerateDataKey', 'kms:Decrypt'})
        self.assertEqual(deny['Effect'], 'Deny')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--parameters', help='offline owner CFN JSON array of ParameterKey/ParameterValue entries; never contacts AWS')
    args = parser.parse_args()
    if args.parameters:
        entries = load(args.parameters)
        values = {}
        for entry in entries:
            if set(entry) != {'ParameterKey', 'ParameterValue'} or entry['ParameterKey'] in values:
                raise ValueError('explicit unique ParameterKey/ParameterValue pairs required')
            values[entry['ParameterKey']] = entry['ParameterValue']
        check_parameters(load(TEMPLATE), values)
        print('Owner parameter shapes and retention ordering: PASS (offline only)')
    suite = unittest.defaultTestLoader.loadTestsFromTestCase(TemplateChecks)
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    return 0 if result.wasSuccessful() else 1


if __name__ == '__main__':
    raise SystemExit(main())
