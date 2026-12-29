"""Render original architecture graphs as Mermaid/SVG; --png uses optional Pillow."""
from pathlib import Path
import argparse
import html
import math
import textwrap

GRAPHS = {
 'architecture': {
  'title': 'AuditProof: components and responsibilities', 'height': 1110,
  'subtitle': 'Implemented financial workflows use a reusable integrity library. Components shown are responsibilities, not one process per box.',
  'zones': [('api_process','API process',350,145,350,465),('customer_storage','Customer-controlled retained storage',990,655,470,165)],
  'nodes': [
   ('browser','Browser console\nNamed users + scoped sessions',35,170,270,105,'client'),
   ('api','Go API + embedded UI\nCredential policy, CSRF, MFA',375,190,300,100,'runtime'),
   ('finance','Finance + report modules\nRules, review and immutable versions',375,335,300,105,'runtime'),
   ('core','Reusable integrity library\nExisting v2 commitments + verification',375,480,300,105,'core'),
   ('db','PostgreSQL 18\nBusiness history + auth state\nRestricted service capabilities',755,235,285,130,'data'),
   ('signer','Isolated signer\nReader login + signing-only key',1100,235,330,110,'signer'),
   ('journal','Public signer result journal\nImmutable signed results',1100,410,330,100,'data'),
   ('publisher','Separate publisher\nQueue lease + publication accounting',755,480,285,110,'signer'),
   ('storage','S3 Object Lock + SSE-KMS\nRetention is customer configured',1015,700,420,95,'data'),
   ('pins','Operator-supplied public pins\nKeyring, policy digest, minimum cycle',35,700,350,100,'client'),
   ('verifier','Offline verifier\nFinancial/report JSON + expected identity',430,885,400,105,'core'),
   ('ai','Planned AI / OWASP adapter\nFuture domain-specific controls',35,480,270,110,'planned')],
  'edges': [
   ('browser','api','same-origin requests',[(305,222),(375,222)],(340,140)),
   ('api','finance','domain operations',[(525,290),(525,335)],None),
   ('finance','core','commit and verify',[(525,440),(525,480)],None),
   ('core','db','controlled\nwrites / reads',[(675,532),(715,532),(715,315),(755,315)],(735,420)),
   ('db','signer','restricted history read',[(1040,280),(1100,280)],(1070,205)),
   ('signer','journal','signed public results',[(1265,345),(1265,410)],None),
   ('journal','publisher','consume results',[(1100,460),(1065,460),(1065,535),(1040,535)],None),
   ('publisher','db','queue /\naccounting only',[(900,480),(900,365)],(915,420)),
   ('publisher','storage','vault module / SDK',[(1040,550),(1230,550),(1230,700)],(1220,615)),
   ('storage','api','verifier-only trust checks',[(1015,745),(725,745),(725,225),(675,225)],(760,690)),
   ('api','verifier','export covered JSON',[(675,265),(695,265),(695,885)],(695,850)),
   ('pins','verifier','trusted expectations',[(210,800),(210,935),(430,935)],(210,875)),
   ('ai','core','planned adapter',[(305,535),(375,535)],None)],
  'notes': ['The vault executable is an operator CLI; the API and publisher also use the vault library. It is not an extra HTTP server.',
            'Signing private keys do not enter the API. Database commit is separate from independently retained checkpoint coverage.',
            'Runtime history remains bounded: 10,000 events / 16 MiB per tenant, with additional financial/report/export budgets.'],
 },
 'financial-workflow': {
  'title': 'AuditProof: financial and report workflows', 'height': 1160,
  'subtitle': 'One review journey is shown. Export reflects the actual recorded review state; human approval is not a universal export prerequisite.',
  'zones': [],
  'nodes': [
   ('csv','Invoice + payment CSVs\nPreview diagnostics + source digests',35,170,320,110,'client'),
   ('accept','Explicit digest acceptance\nImmutable source snapshots',405,170,320,110,'runtime'),
   ('reconcile','Deterministic reconciliation\nINR paise, selected period + cutoff',775,170,320,110,'core'),
   ('exceptions','Findings + source references\nOutstanding, overpayment, exceptions',1140,170,320,110,'runtime'),
   ('propose','Attributed proposals\nPreparer investigates exceptions',1140,365,320,105,'client'),
   ('review','Reviewer dispositions\nDistinct authorized identity',775,365,320,105,'client'),
   ('approval','Eligible human approval\nCan retain unresolved differences',405,365,320,105,'client'),
   ('history','Append-only review history\nLater review invalidates approval',35,365,320,105,'data'),
   ('publish','Signer + publisher\nCover the selected history',35,590,320,110,'signer'),
   ('coverage','Retained checkpoint coverage\nCommit alone is insufficient',405,590,320,110,'data'),
   ('export','Financial JSON / derived CSV\nBind actual review/approval state',775,590,320,110,'runtime'),
   ('offline','Offline financial verification\nRecompute + verify against public pins',1140,590,320,110,'core'),
   ('schedule','Separate report schedule\nRequires a real eligible capture',35,845,320,110,'runtime'),
   ('capture','Captured report inputs\nNo invented historical capture',405,845,320,110,'data'),
   ('version','Immutable report versions\nExplicit predecessor + amendment',775,845,320,110,'runtime'),
   ('report','Report JSON / derived CSV\nCoverage + offline report verification',1140,845,320,110,'core')],
  'edges': [
   ('csv','accept','preview and confirm',[(355,225),(405,225)],None),
   ('accept','reconcile','accepted sources',[(725,225),(775,225)],None),
   ('reconcile','exceptions','computed results',[(1095,225),(1140,225)],None),
   ('exceptions','propose','investigate',[(1300,280),(1300,365)],None),
   ('propose','review','append proposals',[(1140,417),(1095,417)],None),
   ('review','approval','when eligible',[(775,417),(725,417)],None),
   ('approval','history','record decision',[(405,417),(355,417)],None),
   ('review','history','all review state',[(935,470),(935,515),(195,515),(195,470)],(565,515)),
   ('history','publish','selected history',[(195,470),(195,590)],None),
   ('publish','coverage','retain commitments',[(355,645),(405,645)],None),
   ('coverage','export','required trust covered',[(725,645),(775,645)],None),
   ('export','offline','JSON + external pins',[(1095,645),(1140,645)],None),
   ('schedule','capture','actual close/capture',[(355,900),(405,900)],None),
   ('capture','version','captured inputs',[(725,900),(775,900)],None),
   ('version','report','covered selected history',[(1095,900),(1140,900)],None)],
  'notes': ['Reports remain unapproved / not_assessed; reconciliation approval does not approve a report.',
            'Human decisions are explicit. Source amounts and earlier review records are not rewritten by approval.',
            'Verification establishes recorded historical assertions within the trust model, not source truth or current custody.'],
 },
 'trust-boundaries': {
  'title': 'AuditProof: trust and privilege boundaries', 'height': 1195,
  'subtitle': 'Design boundaries are separate from evidence that an operator has independently administered and verified a deployment.',
  'zones': [('clients','Client boundary',25,145,310,430),('runtime','Application / database boundary',360,145,475,610),
            ('signing','Signing boundary',865,145,595,255),('custody','Publication / custody boundary',865,435,595,320),
            ('verify_boundary','Offline verification boundary',25,815,1435,210)],
  'nodes': [
   ('input','Customer-provided inputs\nValidate shape, limits and authority',45,195,270,115,'client'),
   ('people','Named people / machines\nScoped actions + explicit human review',45,390,270,115,'client'),
   ('api','API authorization + MFA\nTenant comes from server policy',385,195,425,110,'runtime'),
   ('db','PostgreSQL business/auth state\nAppend via controlled functions\nNo direct runtime history DML',385,390,425,130,'data'),
   ('accepted','Read-only accepted trust state\nFail closed if required trust is invalid',385,605,425,110,'data'),
   ('key','Signer-only private key\nExcluded from the API process',890,195,250,125,'signer'),
   ('signer','Separate signer identity\nRead history, freeze signed result',1175,195,260,125,'signer'),
   ('publisher','Separate publisher capability\nNo signing key or event append',890,490,545,105,'signer'),
   ('retained','Customer retained objects\nObject Lock / SSE-KMS storage',890,625,545,105,'data'),
   ('pins','Independent public expectations\nTenant / run / report, policy + floor',45,875,425,100,'client'),
   ('verify','Offline verifier executable\nAuthenticates + recomputes selected evidence',535,875,425,100,'core'),
   ('json','Exported historical JSON\nNo private signing key required',1025,875,410,100,'runtime')],
  'edges': [
   ('input','api','untrusted business input',[(315,250),(385,250)],None),
   ('people','api','authorized requests',[(315,445),(345,445),(345,275),(385,275)],None),
   ('api','db','restricted DB capability',[(598,305),(598,390)],None),
   ('accepted','api','trust gate',[(385,660),(350,660),(350,335),(598,335),(598,305)],(350,570)),
   ('db','signer','restricted history read',[(810,435),(845,435),(845,355),(1305,355),(1305,320)],(1070,355)),
   ('key','signer','signing only',[(1140,255),(1175,255)],None),
   ('signer','publisher','public signed result',[(1305,320),(1445,320),(1445,470),(1163,470),(1163,490)],(1345,420)),
   ('publisher','retained','conditional publication',[(1163,595),(1163,625)],None),
   ('retained','accepted','verify / accepted pointer',[(890,677),(810,677)],None),
   ('pins','verify','separately supplied pins',[(470,925),(535,925)],None),
   ('json','verify','selected evidence',[(1025,925),(960,925)],None)],
  'notes': ['HTTP tenant authorization is not database RLS against a compromised API credential.',
            'Administrators can delete data or rewrite an unanchored tail; independently held commitments and floors bound detection.',
            'Signatures and retention do not establish source truth, completeness, latest state or independent human administration.',
            'Local signing/accepted journals are not WORM storage or proof of independent custody.'],
 }
}
COLORS={'client':('#eff6ff','#50719b'),'runtime':('#e8f5f1','#24836c'),'core':('#17394c','#17394c'),
        'data':('#f2f4f7','#64768a'),'signer':('#fff5e5','#ab7629'),'planned':('#f8f5fc','#8973a4')}

def lines_for(label,width,font_size=20):
    result=[]
    for line in label.split('\n'):
        result.extend(textwrap.wrap(line,max(16,int(width/(font_size*.54)))) or [''])
    return result

def render(name, graph, directory, png=False):
    width=1500;height=graph['height'];parts=[f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" role="img" aria-labelledby="title desc">',
      '<title id="title">'+html.escape(graph['title'])+'</title>',
      '<desc id="desc">'+html.escape(graph['subtitle']+' '+' '.join(graph['notes']))+'</desc>',
      '<defs><marker id="arrow" markerWidth="9" markerHeight="9" refX="8" refY="4.5" orient="auto"><path d="M0,0 L9,4.5 L0,9 Z" fill="#718096"/></marker></defs>',
      '<rect width="1500" height="100%" fill="#ffffff"/>',
      '<g font-family="Arial, Helvetica, sans-serif">',
      '<text x="35" y="60" font-size="32" font-weight="700" fill="#17394c">'+html.escape(graph['title'])+'</text>']
    for i,line in enumerate(textwrap.wrap(graph['subtitle'],140)):
        parts.append(f'<text x="35" y="{94+i*23}" font-size="18" fill="#536174">{html.escape(line)}</text>')
    mmd=['flowchart TB']
    for ident,label,x,y,w,h in graph['zones']:
        parts.extend([f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="16" fill="#fafbfd" stroke="#d7dee6" stroke-dasharray="6 5"/>',f'<text x="{x+16}" y="{y+26}" font-size="18" font-weight="700" fill="#536174">{html.escape(label)}</text>'])
    for source,target,label,points,where in graph['edges']:
        path='M'+' L'.join(f'{x},{y}' for x,y in points);dash=' stroke-dasharray="7 5"' if source=='ai' else ''
        parts.append(f'<path d="{path}" fill="none" stroke="#718096" stroke-width="2"{dash} marker-end="url(#arrow)"/>')
        if where:
            x,y=where;labels=label.split('\n');label_width=max(map(len,labels))*8.1+16;top=y-15-(len(labels)-1)*11
            parts.append(f'<rect x="{x-label_width/2}" y="{top}" width="{label_width}" height="{24*len(labels)}" rx="4" fill="white"/>')
            for i,line in enumerate(labels):parts.append(f'<text x="{x}" y="{top+17+i*22}" text-anchor="middle" font-size="15" fill="#536174">{html.escape(line)}</text>')
    for ident,label,x,y,w,h,kind in graph['nodes']:
        fill,stroke=COLORS[kind];dash=' stroke-dasharray="7 5"' if kind=='planned' else '';parts.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="12" fill="{fill}" stroke="{stroke}" stroke-width="2"{dash}/>');lines=lines_for(label,w-24);baseline=y+(h-len(lines)*25)/2+19
        for n,line in enumerate(lines):parts.append(f'<text x="{x+w/2}" y="{baseline+n*25}" text-anchor="middle" font-size="20" fill="{"#ffffff" if kind=="core" else "#17394c"}" font-weight="{700 if n==0 else 400}">{html.escape(line)}</text>')
        pass
    grouped=set()
    def mermaid_node(node, indent='  '):
        ident,label,*rest=node
        return indent+ident+'["'+label.replace('\n','<br/>').replace('"','&quot;')+'"]'
    for zone_id,zone_label,zx,zy,zw,zh in graph['zones']:
        mmd.append('  subgraph '+zone_id+'["'+zone_label+'"]')
        for node in graph['nodes']:
            ident,label,x,y,w,h,kind=node
            if x>=zx and y>=zy and x+w<=zx+zw and y+h<=zy+zh:
                mmd.append(mermaid_node(node,'    '));grouped.add(ident)
        mmd.append('  end')
    for node in graph['nodes']:
        if node[0] not in grouped:mmd.append(mermaid_node(node))
    for source,target,label,points,where in graph['edges']:
        arrow='-.->' if source=='ai' else '-->';mmd.append('  '+source+' '+arrow+'|"'+label.replace('\n','<br/>')+'"| '+target)
    for kind,(fill,stroke) in COLORS.items():
        mmd.append('  classDef '+kind+' fill:'+fill+',stroke:'+stroke+',color:'+('#ffffff' if kind=='core' else '#17394c')+(',stroke-dasharray:7 5' if kind=='planned' else '')+';')
        ids=','.join(node[0] for node in graph['nodes'] if node[-1]==kind)
        if ids:mmd.append('  class '+ids+' '+kind)
    mmd.extend('  %% '+note for note in graph['notes'])
    for i,note in enumerate(graph['notes']):
        parts.append(f'<text x="35" y="{height-26-(len(graph['notes'])-1)*25+i*25}" font-size="17" fill="#536174">{html.escape(note)}</text>')
    parts.append('</g></svg>');(directory/(name+'.svg')).write_text('\n'.join(parts)+'\n');(directory/(name+'.mmd')).write_text('\n'.join(mmd)+'\n')
    if png:render_png(name,graph,directory)

def render_png(name,graph,directory):
    from PIL import Image,ImageDraw,ImageFont
    pairs=[('/System/Library/Fonts/Supplemental/Arial.ttf','/System/Library/Fonts/Supplemental/Arial Bold.ttf'),
           ('/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf','/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf')]
    available=next(((Path(a),Path(b)) for a,b in pairs if Path(a).is_file() and Path(b).is_file()),None)
    if available is None:raise SystemExit('--png requires an available Arial or DejaVu Sans font pair')
    font_path,bold_path=available
    font=lambda n,b=False:ImageFont.truetype(str(bold_path if b else font_path),n)
    image=Image.new('RGB',(1500,graph['height']),'white');d=ImageDraw.Draw(image)
    def text_center(x,y,text,size,color,bold=False):
        f=font(size,bold);bounds=d.textbbox((0,0),text,font=f);d.text((x-(bounds[2]-bounds[0])/2,y),text,font=f,fill=color)
    d.text((35,27),graph['title'],font=font(32,True),fill='#17394c')
    for i,line in enumerate(textwrap.wrap(graph['subtitle'],140)):d.text((35,76+i*23),line,font=font(18),fill='#536174')
    for ident,label,x,y,w,h in graph['zones']:
        d.rounded_rectangle((x,y,x+w,y+h),radius=16,fill='#fafbfd',outline='#d7dee6',width=2);d.text((x+16,y+9),label,font=font(18,True),fill='#536174')
    for source,target,label,points,where in graph['edges']:
        d.line(points,fill='#718096',width=2);a,z=points[-2:];angle=math.atan2(z[1]-a[1],z[0]-a[0]);size=10;ends=[(z[0]-size*math.cos(angle+t),z[1]-size*math.sin(angle+t)) for t in [-.45,.45]];d.polygon([z,*ends],fill='#718096')
        if where:
            x,y=where;labels=label.split('\n');f=font(15);tw=max(d.textbbox((0,0),line,font=f)[2] for line in labels);top=y-16-(len(labels)-1)*11
            d.rounded_rectangle((x-tw/2-8,top,x+tw/2+8,top+24*len(labels)),radius=4,fill='white')
            for i,line in enumerate(labels):text_center(x,top+2+i*22,line,15,'#536174')
    for ident,label,x,y,w,h,kind in graph['nodes']:
        fill,stroke=COLORS[kind];d.rounded_rectangle((x,y,x+w,y+h),radius=12,fill=fill,outline=stroke,width=2);lines=lines_for(label,w-24);top=y+(h-len(lines)*25)/2-2
        for i,line in enumerate(lines):text_center(x+w/2,top+i*25,line,20,'white' if kind=='core' else '#17394c',i==0)
    for i,note in enumerate(graph['notes']):d.text((35,graph['height']-43-(len(graph['notes'])-1)*25+i*25),note,font=font(17),fill='#536174')
    image.save(directory/(name+'.png'))

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--png',action='store_true');args=parser.parse_args();directory=Path(__file__).resolve().parent
    for name,graph in GRAPHS.items():render(name,graph,directory,args.png)
